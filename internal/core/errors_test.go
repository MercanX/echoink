package core

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestCodeOf(t *testing.T) {
	coded := CodedErrorf("disk_full", KindInternal, "yer yok")
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"hata yok":          {nil, ""},
		"kodlu":             {coded, "disk_full"},
		"kodsuz":            {Errorf(KindInput, "boş"), "input"},
		"türsüz":            {errors.New("x"), "internal"},
		"context":           {context.Canceled, "canceled"},
		"kodlu hata içeride": {fmt.Errorf("dış: %w", Errorf(KindNotReady, "orta: %w", coded)), "disk_full"},
	} {
		if got := CodeOf(c.err); got != c.want {
			t.Errorf("%s: kod %q, beklenen %q", name, got, c.want)
		}
	}
}
