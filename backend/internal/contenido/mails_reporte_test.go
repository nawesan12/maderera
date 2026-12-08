package contenido

import (
	"slices"
	"testing"
)

func TestMailsDeLaLista(t *testing.T) {
	ok := map[string][]string{
		"":                                      {},
		"  ":                                    {},
		"Ventas@MJBJ.com.ar":                    {"ventas@mjbj.com.ar"},
		"a@x.com, b@y.com.ar; a@x.com\nc@z.com": {"a@x.com", "b@y.com.ar", "c@z.com"},
	}
	for v, quiere := range ok {
		got, bien := MailsDeLaLista(v)
		if !bien || !slices.Equal(got, quiere) {
			t.Errorf("%q: %v %v, quería %v", v, got, bien, quiere)
		}
	}
	for _, mal := range []string{"ventas", "ventas@", "a@x.com, sin-arroba", "Juan <a@x.com>", "a@localhost"} {
		if _, bien := MailsDeLaLista(mal); bien {
			t.Errorf("%q tendría que estar mal", mal)
		}
	}
}
