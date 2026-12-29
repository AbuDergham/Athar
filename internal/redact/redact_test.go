package redact

import (
	"strings"
	"testing"
)

// The secrets below are made up. Prefixes are joined at run time so that
// secret scanners do not report this file.
func TestSecretsAreHidden(t *testing.T) {
	long := strings.Repeat("aB3dE6gH", 5)
	const s = "Hunter2xyz"
	for name, c := range map[string]struct{ in, secret string }{
		"anthropic":          {"key " + "sk-" + "ant-api03-" + long, long},
		"github":             {"use " + "ghp" + "_" + long + ".", long},
		"github fine":        {"github" + "_pat_" + long, long},
		"slack":              {"xox" + "b-1234-" + long, long},
		"aws id":             {"AKIA" + "ABCDEFGHIJKLMNOP", "ABCDEFGHIJKLMNOP"},
		"aws secret":         {"aws_secret_access_key = " + long, long},
		"google":             {"AIza" + long, long},
		"telegram":           {"123456789:" + "AA" + long, long},
		"jwt":                {"eyJ" + long + "." + long + "." + long, long},
		"bearer":             {"Authorization: Bearer " + long, long},
		"url":                {"postgres://admin:" + s + "@db.local/x", s},
		"env":                {"DB_PASSWORD=" + s, s},
		"yaml":               {"password: " + s + "\nuser: me", s},
		"json":               {`{"password": "` + s + `", "user": "me"}`, s},
		"json, spaces":       {`{"password": "my ` + s + ` pass"}`, s},
		"escaped JSON":       {`"{\"client_secret\": \"` + s + `\"}"`, s},
		"Markdown bold name": {"**Password**: " + s, s},
		"Markdown bold both": {"**Password:** **" + s + "**", s},
		"Markdown code":      {"`API_KEY` = `" + s + "`", s},
		"flag":               {"mysql --password " + s + " -u me", s},
		"prose":              {"the password is " + s, s},
		"Arabic":             {"كلمة السر: " + s, s},
		"Arabic 2":           {"الباسورد هو " + s, s},
		"private key":        {"-----BEGIN OPENSSH PRIVATE KEY-----\n" + long + "\n" + long + "\n-----END OPENSSH PRIVATE KEY-----", long},
		"key, escaped lines": {`-----BEGIN PRIVATE KEY-----\n` + long + `\n-----END PRIVATE KEY-----`, long},
		"key, cut":           {"-----BEGIN RSA PRIVATE KEY-----\n" + long, long},
	} {
		got, n := Text(c.in)
		if strings.Contains(got, c.secret) || n == 0 || !strings.Contains(got, Mark) {
			t.Errorf("%s: %q (%d hidden)", name, got, n)
		}
		if again, m := Text(got); again != got || m != 0 {
			t.Errorf("%s: a second pass changed %q to %q (%d)", name, got, again, m)
		}
	}
}

func TestOrdinaryTextStays(t *testing.T) {
	for _, s := range []string{
		"Deploy the project to the server at https://example.com/a?b=c",
		"func login(token string) error { return nil }",
		"token: string, password: null",
		"password = getPassword()",
		"password = $DB_PASSWORD",
		"password = os.getenv(\"X\")",
		"the skeleton of a task-list, sk-short",
		"commit aafffe2f0b1c2d3e4f5061728394a5b6c7d8e9f0",
		"رتب صفحة المشروع للشاشات الصغيرة",
		"time 12:30:45, ratio 3:4",
	} {
		if got, n := Text(s); got != s || n != 0 {
			t.Errorf("%q became %q", s, got)
		}
	}
}

func TestSurroundingTextStays(t *testing.T) {
	got, n := Text(`{"password": "abc123def", "user": "me"}`)
	if want := `{"password": "[hidden]", "user": "me"}`; got != want || n != 1 {
		t.Errorf("%q (%d), want %q", got, n, want)
	}
}
