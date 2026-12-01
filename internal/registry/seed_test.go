package registry

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSeedFile(t *testing.T) {
	s, store, _ := setup()
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ctx := context.Background()
	ok := write("ok.json", `[{"id":"p9","latitude":56.6,"longitude":12.8,"camera":{"azimuthDeg":90,"hfovDeg":60,"width":640,"height":512}}]`)
	if err := SeedFile(ctx, s, ok); err != nil {
		t.Fatal(err)
	}
	if store.posts["p9"].GetCamera().GetWidth() != 640 {
		t.Fatal("пост не загружен")
	}
	for name, body := range map[string]string{
		"notarray.json": `{}`,
		"badfield.json": `[{"nope":1}]`,
		"invalid.json":  `[{"id":"","latitude":0}]`,
	} {
		if err := SeedFile(ctx, s, write(name, body)); err == nil {
			t.Fatalf("%s: ждали ошибку", name)
		}
	}
	if err := SeedFile(ctx, s, filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("ждали ошибку чтения")
	}
}
