package signup

import "testing"

func validRequest() Request {
	return Request{
		Name:          "Amina Yusuf",
		Email:         "  Amina@Example.com ",
		ServiceTypes:  []string{"interpreting", "Interpreting"},
		LanguagePairs: []LanguagePair{{Source: "EN", Target: "so"}},
		WorkTypes:     []string{"freelance"},
		WorkModes:     []string{"remote"},
		Country:       "ke",
		Consent:       true,
	}
}

func TestValidateAcceptsAndNormalizes(t *testing.T) {
	out, errs := Validate(validRequest())
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if out.Email != "amina@example.com" || out.Country != "KE" || out.LanguagePairs[0].Source != "en" {
		t.Fatalf("not normalized: %+v", out)
	}
	if len(out.ServiceTypes) != 1 {
		t.Fatalf("duplicates not removed: %v", out.ServiceTypes)
	}
	if out.AlertFrequency != "instant" {
		t.Fatalf("default frequency: got %q", out.AlertFrequency)
	}
	if out.WorkCountries == nil {
		t.Fatal("WorkCountries must be an empty slice, not nil")
	}
}

func TestValidateRejects(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Request)
		field  string
	}{
		{"seven language pairs", func(r *Request) {
			r.LanguagePairs = []LanguagePair{{"en", "so"}, {"en", "sw"}, {"en", "ar"}, {"en", "fr"}, {"en", "es"}, {"en", "de"}, {"en", "it"}}
		}, "language_pairs"},
		{"same source and target", func(r *Request) { r.LanguagePairs = []LanguagePair{{"so", "so"}} }, "language_pairs"},
		{"email with display name", func(r *Request) { r.Email = "Bob <bob@example.com>" }, "email"},
		{"email without domain dot", func(r *Request) { r.Email = "bob@localhost" }, "email"},
		{"unknown service type", func(r *Request) { r.ServiceTypes = []string{"cooking"} }, "service_types"},
		{"no consent", func(r *Request) { r.Consent = false }, "consent"},
		{"onsite without city", func(r *Request) { r.WorkModes = []string{"onsite"} }, "city"},
		{"control character in name", func(r *Request) { r.Name = "Amina\x00" }, "name"},
		{"country name instead of code", func(r *Request) { r.Country = "Kenya" }, "country"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := validRequest()
			tt.mutate(&r)
			if _, errs := Validate(r); errs[tt.field] == "" {
				t.Fatalf("expected an error on %q, got %v", tt.field, errs)
			}
		})
	}
}
