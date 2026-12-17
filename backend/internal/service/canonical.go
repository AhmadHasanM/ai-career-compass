package service

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// trackingParams: parameter yang tidak mengubah lowongan yang ditunjuk URL.
var trackingParams = map[string]bool{
	"fbclid": true, "gclid": true, "msclkid": true, "mc_cid": true, "mc_eid": true,
	"trk": true, "trkinfo": true, "trackingid": true, "refid": true, "lipi": true,
	"originalsubdomain": true, "ref": true, "referrer": true, "src": true,
}

var (
	linkedInJobPath  = regexp.MustCompile(`^/jobs/view/(?:[^/]*-)?(\d+)/?$`)
	jobStreetJobPath = regexp.MustCompile(`^/(?:[a-z]{2}/)?job/(\d+)/?$`)
	digitsOnly       = regexp.MustCompile(`^\d+$`)
)

// CanonicalURL menormalkan URL lowongan untuk deduplikasi (PRD F-VD-4): skema dan host huruf kecil,
// tanpa "www.", fragment, port default, parameter tracking, dan garis miring di akhir; parameter
// sisanya diurutkan. Lowongan LinkedIn dan JobStreet diringkas ke ID-nya, karena satu lowongan bisa
// dibuka lewat banyak bentuk URL (subdomain negara, slug judul, halaman pencarian).
// Mengembalikan "" jika URL tidak valid.
func CanonicalURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	query := u.Query()

	switch {
	case host == "linkedin.com" || strings.HasSuffix(host, ".linkedin.com"):
		id := query.Get("currentJobId")
		if m := linkedInJobPath.FindStringSubmatch(u.Path); m != nil {
			id = m[1]
		}
		if digitsOnly.MatchString(id) {
			return "https://linkedin.com/jobs/view/" + id
		}
	case host == "jobstreet.co.id" || host == "jobstreet.com" || strings.HasSuffix(host, ".jobstreet.com"):
		id := query.Get("jobId")
		if m := jobStreetJobPath.FindStringSubmatch(u.Path); m != nil {
			id = m[1]
		}
		if digitsOnly.MatchString(id) {
			return "https://jobstreet.com/job/" + id
		}
	}

	if port := u.Port(); port != "" && !(u.Scheme == "http" && port == "80") && !(u.Scheme == "https" && port == "443") {
		host += ":" + port
	}
	path := u.EscapedPath()
	if len(path) > 1 {
		path = strings.TrimRight(path, "/")
	}
	if path == "/" {
		path = ""
	}

	keys := make([]string, 0, len(query))
	for k := range query {
		lk := strings.ToLower(k)
		if trackingParams[lk] || strings.HasPrefix(lk, "utm_") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var qs []string
	for _, k := range keys {
		vals := query[k]
		sort.Strings(vals)
		for _, v := range vals {
			qs = append(qs, url.QueryEscape(k)+"="+url.QueryEscape(v))
		}
	}

	out := strings.ToLower(u.Scheme) + "://" + host + path
	if len(qs) > 0 {
		out += "?" + strings.Join(qs, "&")
	}
	return out
}
