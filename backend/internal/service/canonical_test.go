package service

import "testing"

func TestCanonicalURL(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"tracking dan fragment dibuang", "https://Careers.Example.com/jobs/123/?utm_source=x&utm_medium=y&ref=abc#apply",
			"https://careers.example.com/jobs/123"},
		{"www dan port default dibuang", "https://www.example.com:443/job", "https://example.com/job"},
		{"port lain dipertahankan", "http://example.com:8080/job", "http://example.com:8080/job"},
		{"parameter penting diurutkan", "https://example.com/apply?b=2&a=1&gclid=z", "https://example.com/apply?a=1&b=2"},
		{"root tanpa garis miring", "https://example.com/", "https://example.com"},
		{"linkedin dengan slug dan subdomain negara",
			"https://id.linkedin.com/jobs/view/ai-engineer-at-gojek-3912345678?refId=abc&trackingId=x",
			"https://linkedin.com/jobs/view/3912345678"},
		{"linkedin hanya id", "https://www.linkedin.com/jobs/view/3912345678/", "https://linkedin.com/jobs/view/3912345678"},
		{"linkedin dari halaman pencarian", "https://www.linkedin.com/jobs/search/?currentJobId=3912345678&keywords=ai",
			"https://linkedin.com/jobs/view/3912345678"},
		{"jobstreet path", "https://id.jobstreet.com/id/job/81234567?type=standard&ref=search-standalone",
			"https://jobstreet.com/job/81234567"},
		{"jobstreet dari halaman pencarian", "https://id.jobstreet.com/id/ai-engineer-jobs?jobId=81234567",
			"https://jobstreet.com/job/81234567"},
		{"jobstreet domain lama", "https://www.jobstreet.co.id/job/81234567", "https://jobstreet.com/job/81234567"},
		{"linkedin tanpa id jatuh ke aturan umum", "https://www.linkedin.com/company/gojek/jobs/",
			"https://linkedin.com/company/gojek/jobs"},
		{"bukan http", "ftp://example.com/a", ""},
		{"tanpa host", "/jobs/1", ""},
		{"tidak bisa di-parse", "http://exa mple.com/%zz", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CanonicalURL(c.in); got != c.want {
				t.Errorf("CanonicalURL(%q) = %q, mau %q", c.in, got, c.want)
			}
		})
	}
}
