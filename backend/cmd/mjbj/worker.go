package main

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"mjbj/internal/auth"
	avisosT10 "mjbj/internal/avisos"
	"mjbj/internal/bitacora"
	"mjbj/internal/campanas"
	"mjbj/internal/cola"
	"mjbj/internal/conector"
	"mjbj/internal/conexiones"
	"mjbj/internal/contenido"
	"mjbj/internal/email"
	"mjbj/internal/facturacion"
	"mjbj/internal/fotoslote"
	"mjbj/internal/limites"
	"mjbj/internal/notificaciones"
	"mjbj/internal/pagos"
	"mjbj/internal/pedidos"
	"mjbj/internal/plataforma"
	"mjbj/internal/portal"
	"mjbj/internal/precios"
	"mjbj/internal/productos"
	"mjbj/internal/profesionales"
	"mjbj/internal/push"
	"mjbj/internal/reportes"
	"mjbj/internal/revalidar"
	"mjbj/internal/sqlc"
	"mjbj/internal/subidas"
	"mjbj/internal/sucursales"
	"mjbj/internal/tareas"
	"mjbj/internal/vigia"
	"mjbj/internal/whatsapp"
)

type configWorker struct {
	Base      plataforma.ConfigBase
	Revalidar revalidar.Config
	Push      push.Config
	Google    contenido.ConfigGoogle
	// La casilla de la maderera (EMAIL_CONTACTO): el reporte del catálogo.
	Contacto contenido.ConfigContacto
	WhatsApp whatsapp.Config
	Email    email.Config
	Campanas campanas.Config
	Pagos    pagos.Config
	Correo   configCorreo
	// La carpeta de las fotos: la limpieza de las fotos pendientes borra
	// los archivos que nadie reclamó.
	Subidas subidas.Config
	// La casilla que manda los avisos: sus rebotes (casos de la cuarta
	// tanda, 72).
	Rebotes conexiones.ConfigRebotes
	// A quién más le llegan los avisos del sistema (AVISOS_SISTEMA) y con
	// qué se compara el dominio y el reloj (internal/vigia).
	Vigia vigia.Config
	// Cuándo vence un pedido de la tienda o del bot que nadie pagó.
	Vencimiento pedidos.ConfigVencimiento
}

// El worker: la cola (todos los tipos: la de Next ya no existe) y las tareas
// periódicas. Reemplazó al contenedor `cron`, que le pegaba a /api/tareas de
// Next.
func correrWorker() error {
	log := plataforma.Registro("worker")
	cfg, err := plataforma.Cargar[configWorker]()
	if err != nil {
		return err
	}
	ctx, parar := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer parar()
	pool, err := cfg.Base.Pool(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	// Los presupuestos y los correos firman con lo editado de cada sucursal.
	sucursales.Configurar(pool)
	// La cuenta de Mercado Pago conectada por OAuth (pagos.Conexion).
	conexionMP, err := pagos.NuevaConexion(pool, cfg.Pagos.ClaveCifrado)
	if err != nil {
		return err
	}
	cfg.Pagos = cfg.Pagos.ConConexion(conexionMP)
	q := sqlc.New(pool)

	avisos := push.Nuevo(cfg.Push, q, log)
	c := cola.Nueva(q, log)
	c.AlFallar = func(ctx context.Context, tipo, mensaje string) {
		if len(mensaje) > 140 {
			mensaje = mensaje[:140]
		}
		avisos.Avisar(ctx, push.Aviso{
			Titulo: "Un trabajo automático no se pudo hacer", Cuerpo: tipo + ": " + mensaje,
			URL: "/admin/sistema", Etiqueta: "trabajo-fallido", Pantalla: "/admin/sistema", // la pantalla existe desde M2S2-061
		})
	}
	c.Registrar(revalidar.Tipo, revalidar.Manejador(cfg.Revalidar))
	// Los avisos de Mercado Pago que deja el webhook (tanda 6): acreditar y
	// encolar el aviso al cliente (pago.resultado, internal/notificaciones).
	c.Registrar(pagos.TipoAviso, pagos.Nuevo(pool, cfg.Pagos, log).Manejador())

	// Las tareas que ya son de Go. Cada tanda suma las suyas.
	lista := []tareas.Tarea{{
		// Las reseñas nuevas de Google entran sin publicar; la parte de
		// candidatos a baja de la tarea «semanal» sigue en TS hasta la tanda 3.
		Nombre: "resenas-google", Frecuencia: tareas.Semana, DesdeHora: 6, DesdeDia: time.Monday,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			r, err := contenido.Nuevo(pool, nil, log).SincronizarGoogle(ctx, cfg.Google)
			var eg *contenido.ErrGoogle
			if errors.As(err, &eg) {
				return map[string]any{"resenasNuevas": 0, "resenasError": eg.Mensaje}, nil
			}
			if err != nil {
				return nil, err
			}
			return map[string]any{"resenasNuevas": r.Nuevas, "resenasError": nil}, nil
		},
	}, {
		// Avisa cuántos productos son candidatos a baja (no da de baja nada).
		Nombre: "candidatos-baja", Frecuencia: tareas.Semana, DesdeHora: 7, DesdeDia: time.Monday,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			s := productos.Nuevo(pool, nil, log)
			meses, err := s.MesesSinVender(ctx)
			if err != nil {
				return nil, err
			}
			c, err := s.Candidatos(ctx, meses, time.Now())
			if err != nil {
				return nil, err
			}
			if n := len(c); n > 0 {
				titulo := strconv.Itoa(n) + " productos para revisar"
				if n == 1 {
					titulo = "1 producto para revisar"
				}
				avisos.Avisar(ctx, push.Aviso{
					Titulo: titulo, Cuerpo: "No se venden, no tienen stock o no tienen precio. Revisá si se dan de baja.",
					URL: "/admin/productos/candidatos", Etiqueta: "candidatos-baja", Pantalla: "/admin/productos",
				})
			}
			return map[string]any{"candidatosDeBaja": len(c)}, nil
		},
	}}

	// WhatsApp: los payloads del webhook, los estados que llegaron antes que
	// el mensaje y los reintentos de los adjuntos; y la copia diaria de las
	// plantillas de Meta (por si cambió alguna sin que llegara el webhook).
	wa := whatsapp.Nuevo(pool, cfg.WhatsApp, avisos, log)
	wa.ConBuscador(buscadorDelBot(pool), fichaDelBot(pool))
	wa.ConCortes(corteadorDelBot(pool, log)).ConPedidos(pedidorDelBot(pool, log))
	wa.Registrar(c)
	// La vigía: lo que falla por fuera del código (el token de WhatsApp, el
	// correo, ARCA, los respaldos, el disco…), con un aviso por falla y otro
	// cuando vuelve a andar (casos de operación y fallas).
	go correrVigia(ctx, pool, cfg, conexionMP, wa, avisos, log)
	// Lo que hacían las tareas «cada-hora» y «diaria» de lib/tareas.
	lista = append(lista, tareas.Tarea{
		// Vence en la portada lo que venció (banners, promociones, eventos):
		// Next vuelve a armar esas etiquetas.
		Nombre: "vencer-portada", Frecuencia: tareas.Hora,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			err := revalidar.Encolar(ctx, q, revalidar.Aviso{Etiquetas: []string{"contenido", "eventos"}})
			return map[string]any{"invalidadas": 2}, err
		},
	}, tareas.Tarea{
		// Las ofertas que vencieron vuelven al precio de antes (M2S2-030).
		Nombre: "vencer-ofertas", Frecuencia: tareas.Hora,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			n, err := precios.Nuevo(pool, log).VencerOfertas(ctx)
			if err == nil && n > 0 {
				err = revalidar.Encolar(ctx, q, revalidar.Aviso{Etiquetas: []string{"catalogo"}})
			}
			return map[string]any{"vencidas": n}, err
		},
	}, tareas.Tarea{
		// El parte del día al panel (lo pendiente del admin, lo urgente
		// primero) y la limpieza de las tablas que crecen solas.
		Nombre: "parte-y-limpieza", Frecuencia: tareas.Dia, DesdeHora: 7,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			// Los links de entrar vencidos: cada «mandame un link» suma uno.
			if n, err := auth.LimpiarEnlaces(ctx, pool); err != nil {
				log.Warn("no se pudieron limpiar los links vencidos", "error", err)
			} else if n > 0 {
				log.Info("links vencidos borrados", "cantidad", n)
			}
			filas, err := reportes.Nuevo(pool, log).PendientesDelRol(ctx, sqlc.StaffRoleAdmin)
			if err != nil {
				return nil, err
			}
			if aviso, ok := avisoDelParte(filas); ok {
				avisos.Avisar(ctx, aviso)
			}
			limpias, err := limites.Nuevo(q, log).LimpiarViejas(ctx)
			if err != nil {
				return nil, err
			}
			corridas, err := pool.Exec(ctx, `DELETE FROM tareas_corridas WHERE iniciada_at < now() - interval '90 days'`)
			if err != nil {
				return nil, err
			}
			hechos, err := pool.Exec(ctx, `DELETE FROM trabajos WHERE estado = 'hecho' AND terminado_at < now() - interval '30 days'`)
			if err != nil {
				return nil, err
			}
			// Lo que deja tirado el conector de Claude (apps que no se
			// conectaron, códigos y tokens vencidos) y los lotes de fotos
			// que nadie confirmó, con sus archivos.
			if n, err := conector.Limpiar(ctx, pool); err != nil {
				log.Warn("no se pudo limpiar el conector", "error", err)
			} else {
				log.Info("conector limpio", "borrados", n)
			}
			if n, err := fotoslote.Nuevo(pool, subidas.Nuevo(cfg.Subidas), cfg.Subidas.CarpetaPrivada, log).Limpiar(ctx); err != nil {
				log.Warn("no se pudieron limpiar los lotes de fotos", "error", err)
			} else if n > 0 {
				log.Info("lotes de fotos vencidos borrados", "cantidad", n)
			}
			// Lo que Go anotó de las ventas que pidieron firma: sirve diez
			// minutos (autorizacion.GuardarVentaPorAutorizar).
			if _, err := pool.Exec(ctx, `DELETE FROM ventas_por_autorizar WHERE created_at < now() - interval '1 day'`); err != nil {
				return nil, err
			}
			return map[string]any{"parte": len(filas), "limitesBorrados": limpias, "corridasBorradas": corridas.RowsAffected(),
				"trabajosBorrados": hechos.RowsAffected()}, nil
		},
	})
	lista = append(lista, tareas.Tarea{
		// Las fotos subidas en un alta que no se guardó (00491): se borran
		// con su archivo después de un día.
		Nombre: "fotos-pendientes", Frecuencia: tareas.Hora,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			prod := productos.Nuevo(pool, subidas.Nuevo(cfg.Subidas), log)
			n, err := prod.LimpiarFotosPendientes(ctx, productos.VidaDeFotoPendiente)
			if err != nil {
				return map[string]any{"fotosPendientesBorradas": n}, err
			}
			// Y las sacadas de un producto hace más de treinta días (00840).
			sacadas, err := prod.LimpiarFotosSacadas(ctx, productos.VidaDeFotoSacada)
			return map[string]any{"fotosPendientesBorradas": n, "fotosSacadasBorradas": sacadas}, err
		},
	})
	lista = append(lista, tareas.Tarea{
		Nombre: "plantillas-whatsapp", Frecuencia: tareas.Dia, DesdeHora: 6,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			if wa.Proveedor().ID() != "cloud" {
				return map[string]any{"plantillasWhatsapp": "modo demostración"}, nil
			}
			r, err := wa.SincronizarPlantillas(ctx)
			if err != nil {
				return nil, err
			}
			if r.Error != "" {
				return map[string]any{"plantillasWhatsapp": r.Error}, nil
			}
			return map[string]any{"plantillasWhatsapp": r.Total}, nil
		},
	})

	// Campañas y avisos (tanda 10): las tandas de las campañas, los correos
	// que rebotaron temporalmente (los encola también el despacharEmail del
	// TS), y cada minuto las campañas programadas cuya hora llegó.
	correoT10 := email.Elegir(cfg.Email, log)
	camp := campanas.Nuevo(pool, cfg.Campanas, correoT10, avisos, log)
	c.Registrar(campanas.TipoTanda, camp.ManejadorTanda())
	c.Registrar(avisosT10.TipoReintento, avisosT10.Nuevo(pool, correoT10, cfg.Email.Remitente, log).ManejadorReintento())
	// Los recordatorios de los eventos de mañana (salían de la «diaria» de
	// lib/tareas, a las 7).
	eventos := profesionales.Nuevo(pool, avisosT10.Nuevo(pool, correoT10, cfg.Email.Remitente, log), cfg.Campanas.URLDelSitio(), log)
	// Los avisos al cliente de un recibo, un cheque rechazado y un
	// comprobante (los encolan cobros y facturación al confirmar).
	// Y los que eran del TS (lib/notificaciones): el pedido recibido y su
	// venta nueva al panel, el pedido que avanzó, el pago acreditado
	// (pago.resultado), el presupuesto pedido y el remito para firmar o
	// firmado. Con esto la cola de Next quedó sin trabajos.
	notificaciones.Nuevo(pool, cfg.Campanas.URLDelSitio(), avisosT10.Nuevo(pool, correoT10, cfg.Email.Remitente, log), wa,
		facturacion.Nuevo(pool, log), log).ConPanel(avisos, eventos).Registrar(c)
	// El certificado del correo propio lo renueva Caddy; Stalwart lo vuelve a
	// leer cuando se le pide. Sin correo propio (sin CORREO_ADMIN_CLAVE), nada.
	if cfg.Correo.AdminClave != "" {
		lista = append(lista, tareas.Tarea{
			Nombre: "correo-certificado", Frecuencia: tareas.Dia, DesdeHora: 5,
			Ejecutar: func(ctx context.Context) (map[string]any, error) {
				return nil, recargarCertificadoDelCorreo(ctx, cfg.Correo, &http.Client{Timeout: 30 * time.Second})
			},
		})
	}
	if cfg.Pagos.OAuthConfigurado() {
		lista = append(lista, tareas.Tarea{
			// El token de la cuenta conectada dura 180 días: se renueva
			// cuando faltan 60 (pagos.RenovarAntes).
			Nombre: "mercadopago-renovar", Frecuencia: tareas.Dia, DesdeHora: 4,
			Ejecutar: func(ctx context.Context) (map[string]any, error) {
				cli := &http.Client{Timeout: 30 * time.Second}
				r, err := conexionMP.Renovar(ctx, cfg.Pagos, cli)
				if err != nil {
					return r, err
				}
				// Y si el permiso sigue andando: revocado desde Mercado Pago,
				// se ve en el inicio (casos de la cuarta tanda, 74).
				v, err := conexionMP.Verificar(ctx, cfg.Pagos, cli)
				if r == nil {
					r = map[string]any{}
				}
				r["verificacion"] = v
				return r, err
			},
		})
	}
	// Lo que vence o se corta (casos de la cuarta tanda, 72 a 75).
	lista = append(lista, tareasCasosLN(c, pool, cfg, conexionMP, avisos, wa, log)...)
	lista = append(lista, tareas.Tarea{
		// La reseña después de comprar (casos, 34): a los dos días de
		// entregado, un correo por pedido, una sola vez.
		Nombre: "pedir-resenas", Frecuencia: tareas.Dia, DesdeHora: 10,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			n, err := portal.Nuevo(pool).PedirResenas(ctx, avisosT10.Nuevo(pool, correoT10, cfg.Email.Remitente, log),
				cfg.Campanas.URLDelSitio(), cfg.Campanas.Secreto, time.Now())
			return map[string]any{"resenasPedidas": n}, err
		},
	})
	lista = append(lista, tareas.Tarea{
		// Los presupuestos enviados que el cliente nunca contestó, un mes
		// después de vencer (pedidos.GraciaDeVencidos).
		Nombre: "vencer-presupuestos", Frecuencia: tareas.Dia, DesdeHora: 6,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			n, err := pedidos.Nuevo(pool, log).VencerPresupuestos(ctx)
			return map[string]any{"presupuestosVencidos": n}, err
		},
	}, tareas.Tarea{
		// Los pedidos de la tienda y del bot que nadie pagó (revisión de
		// seguridad, 22/12): se cancelan solos y la mercadería vuelve a
		// estar disponible (pedidos.VencerSinPagar).
		Nombre: "vencer-pedidos-sin-pagar", Frecuencia: tareas.Hora,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			vencidos, err := pedidos.Nuevo(pool, log).VencerSinPagar(ctx, cfg.Vencimiento)
			if n := len(vencidos); n > 0 {
				titulo := strconv.Itoa(n) + " pedidos vencieron sin pagar"
				cuerpo := "Se cancelaron solos y la mercadería volvió a estar disponible."
				url := "/admin/pedidos?ver=historial&estado=cancelado"
				if n == 1 {
					titulo = "El pedido " + vencidos[0].Numero + " venció sin pagar"
					cuerpo = "Se canceló solo y la mercadería volvió a estar disponible."
					url = "/admin/pedidos/" + vencidos[0].ID
				}
				avisos.Avisar(ctx, push.Aviso{Titulo: titulo, Cuerpo: cuerpo, URL: url, Etiqueta: "pedidos-vencidos", Pantalla: "/admin/pedidos"})
			}
			return map[string]any{"pedidosVencidos": len(vencidos)}, err
		},
	}, tareas.Tarea{
		Nombre: "recordatorios-eventos", Frecuencia: tareas.Dia, DesdeHora: 7,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			n, err := eventos.EnviarRecordatorios(ctx)
			return map[string]any{"recordatorios": n}, err
		},
	})
	lista = append(lista, tareas.Tarea{
		// Quiénes bajaron el catálogo de Moldava la semana pasada, de lunes a
		// domingo (la clienta, 8/12/2026): a la casilla de la maderera, a la
		// campana del panel y al teléfono. Una vez por semana aunque corra
		// dos (contenido.ReportarSemana).
		Nombre: "reporte-catalogo", Frecuencia: tareas.Semana, DesdeHora: 8, DesdeDia: time.Monday,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			r, err := contenido.Nuevo(pool, nil, log).ReportarSemana(ctx, time.Now(), contenido.DestinoDelReporte{
				Correo:   avisosT10.Nuevo(pool, correoT10, cfg.Email.Remitente, log),
				Push:     avisos,
				Contacto: cfg.Contacto,
			})
			return map[string]any{"semana": r.Semana, "personas": r.Personas, "yaReportada": r.YaReportada}, err
		},
	})
	lista = append(lista, tareas.Tarea{
		// Los empleados de temporada (casos, 54): al día siguiente de su
		// último día, la baja sola, como «Dar de baja». Cada hora, para que
		// no dependa de a qué hora arrancó el worker.
		Nombre: "vencer-temporadas", Frecuencia: tareas.Hora,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			vencidos, err := auth.VencerTemporadas(ctx, pool, time.Now())
			for _, v := range vencidos {
				desc := "Dio de baja a " + v.Nombre + " del personal: su temporada terminó el " + diaDeTemporada(v.Hasta)
				if v.SinBaja {
					desc = v.Nombre + " terminó su temporada el " + diaDeTemporada(v.Hasta) + " pero es el único admin: sigue en el personal"
				}
				bitacora.AnotarDelSistema(ctx, q, log, sqlc.AccionAuditoriaEliminar, "usuario", v.ID, desc)
				if !v.SinBaja {
					_, _ = pool.Exec(ctx, `UPDATE sellers SET activo = false WHERE nombre = $1`, v.Nombre)
				}
			}
			return map[string]any{"temporadasVencidas": len(vencidos)}, err
		},
	}, tareas.Tarea{
		// El aviso a la dueña, unos días antes (auth.AvisarDiasAntes).
		Nombre: "avisar-temporadas", Frecuencia: tareas.Dia, DesdeHora: 8,
		Ejecutar: func(ctx context.Context) (map[string]any, error) {
			proximos, err := auth.PorVencer(ctx, pool, time.Now())
			for _, v := range proximos {
				titulo := v.Nombre + " deja de entrar el " + diaDeTemporada(v.Hasta)
				if v.Hasta == auth.HoyEnArgentina(time.Now()) {
					titulo = "Hoy es el último día de " + v.Nombre
				}
				bitacora.AnotarDelSistema(ctx, q, log, sqlc.AccionAuditoriaEditar, "usuario", v.ID, titulo)
				avisos.Avisar(ctx, push.Aviso{Titulo: titulo, Cuerpo: "Es de temporada: al día siguiente se da de baja sola. Para que siga, cambiale la fecha en Personal.",
					URL: "/admin/personal", Etiqueta: "temporada", Pantalla: "/admin/personal"})
			}
			return map[string]any{"temporadasAvisadas": len(proximos)}, err
		},
	})
	go func() {
		minuto := time.NewTicker(time.Minute)
		defer minuto.Stop()
		for {
			if n, err := camp.IniciarProgramadas(ctx); err != nil {
				log.Error("campañas programadas", "error", err)
			} else if n > 0 {
				log.Info("campañas programadas", "iniciadas", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-minuto.C:
			}
		}
	}()

	// Los ajustes de precios programados (casos, 56): el aumento del 1.º entra
	// solo, en el minuto pedido. Una vez: el estado cambia en la misma
	// transacción que los precios.
	go func() {
		prec := precios.Nuevo(pool, log)
		minuto := time.NewTicker(time.Minute)
		defer minuto.Stop()
		for {
			if n, err := prec.AplicarProgramados(ctx, time.Now()); err != nil {
				log.Error("ajustes programados", "error", err)
			} else if n > 0 {
				log.Info("ajustes programados", "aplicados", n)
				if err := revalidar.Encolar(ctx, q, revalidar.Aviso{Etiquetas: []string{"catalogo"}}); err != nil {
					log.Error("ajustes programados: revalidar", "error", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-minuto.C:
			}
		}
	}()

	// Las facturas que ARCA no autorizó porque no contestaba: se vuelven a
	// pedir solas (casos, 36). La primera vuelta, al arrancar: un worker
	// reiniciado no espera diez minutos.
	go func() {
		fact := facturacion.Nuevo(pool, log)
		cada := time.NewTicker(facturacion.CadaCuantoReintentar)
		defer cada.Stop()
		for {
			vuelta, cancelar := context.WithTimeout(ctx, 5*time.Minute)
			if r, err := fact.ReintentarPendientes(vuelta); err != nil {
				log.Error("arca: reintento de lo pendiente", "error", err)
			} else if r.Autorizados > 0 || r.SinConexion {
				log.Info("arca: reintento de lo pendiente", "autorizados", r.Autorizados, "pendientes", r.Pendientes, "sinConexion", r.SinConexion)
			}
			cancelar()
			select {
			case <-ctx.Done():
				return
			case <-cada.C:
			}
		}
	}()

	// Un trabajo nuevo despierta al worker en el acto (el trigger de
	// `trabajos`); la vuelta de 2 s queda para los reintentos que vencen y
	// por si la escucha se cae.
	urlBase, err := cfg.Base.URLConexion()
	if err != nil {
		return err
	}
	despertar := cola.Despertador(ctx, urlBase, log)

	log.Info("worker andando")
	reloj := time.NewTicker(2 * time.Second)
	defer reloj.Stop()
	ultimaRevision := time.Time{}
	seguir := false
	for {
		if !seguir {
			select {
			case <-ctx.Done():
				log.Info("apagando")
				return nil
			case <-reloj.C:
			case <-despertar:
			}
		} else if ctx.Err() != nil {
			log.Info("apagando")
			return nil
		}
		seguir = false
		// Lo que está a mitad de hacerse termina aunque llegue el SIGTERM:
		// el contexto de la pasada no es el de la señal. Cada trabajo tiene
		// su plazo (cola.PlazoPorTrabajo) y las tareas el suyo: antes los
		// cinco minutos eran de toda la pasada, y las tareas corrían con lo
		// que dejara la cola.
		if r, err := c.Procesar(context.Background(), 100); err != nil {
			log.Error("cola", "error", err)
		} else if n := r.Hechos + r.Reintentos + r.Fallidos; n > 0 {
			log.Info("cola", "hechos", r.Hechos, "reintentos", r.Reintentos, "fallidos", r.Fallidos)
			// Llenó el tope: puede haber más esperando; otra pasada ya.
			seguir = n >= 100
		}
		if time.Since(ultimaRevision) >= time.Minute {
			ultimaRevision = time.Now()
			for _, t := range lista {
				tarea, cancelar := context.WithTimeout(context.Background(), 5*time.Minute)
				if _, err := tareas.Correr(tarea, q, log, t, time.Now()); err != nil {
					log.Error("tarea", "nombre", t.Nombre, "error", err)
				}
				cancelar()
			}
		}
	}
}

// avisoDelParte es el push «Para hoy» con lo pendiente del admin, lo urgente
// primero. Va solo a los dispositivos del admin: sin rol salía a todos, y
// el aserradero recibía los cobros y las facturas de la dueña (mes 23).
func avisoDelParte(filas []reportes.Pendiente) (push.Aviso, bool) {
	if len(filas) == 0 {
		return push.Aviso{}, false
	}
	var urgentes []reportes.Pendiente
	for _, f := range filas {
		if f.Urgente {
			urgentes = append(urgentes, f)
		}
	}
	primeras := filas
	titulo := "Para hoy en la maderera"
	if len(urgentes) > 0 {
		primeras = urgentes
		titulo = "Para hoy: " + strconv.Itoa(len(urgentes)) + " cosas urgentes"
		if len(urgentes) == 1 {
			titulo = "Para hoy: 1 cosa urgente"
		}
	}
	if len(primeras) > 3 {
		primeras = primeras[:3]
	}
	var partes []string
	for _, f := range primeras {
		partes = append(partes, strconv.Itoa(f.Cantidad)+" "+f.Texto)
	}
	return push.Aviso{Titulo: titulo, Cuerpo: strings.Join(partes, " · "), URL: "/admin", Etiqueta: "parte-del-dia",
		Roles: []sqlc.StaffRole{sqlc.StaffRoleAdmin}}, true
}

// diaDeTemporada: «2027-03-15» es «15/03/2027».
func diaDeTemporada(d string) string {
	if len(d) != 10 {
		return d
	}
	return d[8:10] + "/" + d[5:7] + "/" + d[0:4]
}
