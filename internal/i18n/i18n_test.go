package i18n

import "testing"

func TestMatch(t *testing.T) {
	if got := Match("fr-FR,fr;q=0.9,en;q=0.8"); got != "fr" {
		t.Fatalf("fr header: %s", got)
	}
	if got := Match("en-GB,en;q=0.8"); got != "en" {
		t.Fatalf("en header: %s", got)
	}
	if got := Match("de-DE,de;q=0.9"); got != "en" {
		t.Fatalf("fallback: %s", got)
	}
	if got := Match(""); got != "en" {
		t.Fatalf("empty: %s", got)
	}
}

func TestSplit(t *testing.T) {
	lang, rest, ok := Split("/fr/login")
	if !ok || lang != "fr" || rest != "/login" {
		t.Fatalf("%s %s %v", lang, rest, ok)
	}
	lang, rest, ok = Split("/en")
	if !ok || lang != "en" || rest != "/" {
		t.Fatalf("root %s %s %v", lang, rest, ok)
	}
	if _, _, ok := Split("/login"); ok {
		t.Fatal("bare login should not match")
	}
}

func TestCatalogsMatch(t *testing.T) {
	for key := range en {
		if _, ok := fr[key]; !ok {
			t.Errorf("french missing %s", key)
		}
	}
	for key := range fr {
		if _, ok := en[key]; !ok {
			t.Errorf("english missing %s", key)
		}
	}
}

func TestFallback(t *testing.T) {
	if T("fr", "title.vault") != "XGBackup Vault" {
		t.Fatal(T("fr", "title.vault"))
	}
	if T("fr", "nav.back") == "Back" {
		t.Fatal("french back missing")
	}
	if T("de", "nav.back") != "Back" {
		t.Fatal("unknown language should use english")
	}
}
