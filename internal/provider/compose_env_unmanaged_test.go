package provider

import (
	"reflect"
	"testing"
)

func TestEnvLineKey(t *testing.T) {
	cases := []struct {
		line string
		key  string
		ok   bool
	}{
		{"IMAGE_TAG=sha-abc1234", "IMAGE_TAG", true},
		{"  IMAGE_TAG = sha-abc1234  ", "IMAGE_TAG", true},
		{"export IMAGE_TAG=sha-abc1234", "IMAGE_TAG", true},
		{"URL=https://x.y/?a=b", "URL", true},
		{"EMPTY=", "EMPTY", true},
		{"", "", false},
		{"   ", "", false},
		{"# IMAGE_TAG=commented", "", false},
		{"NO_EQUALS", "", false},
		{"=value", "", false},
	}
	for _, c := range cases {
		key, ok := envLineKey(c.line)
		if key != c.key || ok != c.ok {
			t.Errorf("envLineKey(%q) = (%q, %v), want (%q, %v)", c.line, key, ok, c.key, c.ok)
		}
	}
}

func TestEnvKeysPresent(t *testing.T) {
	env := "A=1\nIMAGE_TAG=x\n# OTHER=1\nIMAGE_TAG=y\nOTHER=2"
	got := envKeysPresent(env, []string{"OTHER", "IMAGE_TAG", "MISSING"})
	want := []string{"IMAGE_TAG", "OTHER"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("envKeysPresent = %v, want %v", got, want)
	}
	if got := envKeysPresent(env, nil); got != nil {
		t.Errorf("envKeysPresent with no keys = %v, want nil", got)
	}
}

func TestStripEnvKeys(t *testing.T) {
	cases := []struct {
		name string
		env  string
		keys []string
		want string
	}{
		{"no keys", "A=1\nB=2", nil, "A=1\nB=2"},
		{"empty env", "", []string{"A"}, ""},
		{"removes key, keeps the rest", "A=1\nIMAGE_TAG=sha-1\nB=2", []string{"IMAGE_TAG"}, "A=1\nB=2"},
		{"keeps comments and blanks", "# header\n\nIMAGE_TAG=x\nA=1\n", []string{"IMAGE_TAG"}, "# header\n\nA=1\n"},
		{"commented key is not a definition", "# IMAGE_TAG=x\nA=1", []string{"IMAGE_TAG"}, "# IMAGE_TAG=x\nA=1"},
		{"removes every definition", "IMAGE_TAG=a\nA=1\nexport IMAGE_TAG=b", []string{"IMAGE_TAG"}, "A=1"},
		{"does not match prefixes", "IMAGE_TAG_OLD=a\nIMAGE_TAG=b", []string{"IMAGE_TAG"}, "IMAGE_TAG_OLD=a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := stripEnvKeys(c.env, c.keys); got != c.want {
				t.Errorf("stripEnvKeys = %q, want %q", got, c.want)
			}
		})
	}
}

func TestMergeUnmanagedEnv(t *testing.T) {
	cases := []struct {
		name    string
		managed string
		remote  string
		keys    []string
		want    string
	}{
		{
			name:    "no unmanaged keys sends the managed env unchanged",
			managed: "A=1\nB=2",
			remote:  "A=old\nIMAGE_TAG=sha-1",
			want:    "A=1\nB=2",
		},
		{
			name:    "keeps the remote value of an unmanaged key",
			managed: "A=2\nB=3",
			remote:  "A=1\nIMAGE_TAG=sha-abc1234",
			keys:    []string{"IMAGE_TAG"},
			want:    "A=2\nB=3\nIMAGE_TAG=sha-abc1234",
		},
		{
			name:    "managed values never come from remote",
			managed: "SECRET=new",
			remote:  "SECRET=old\nIMAGE_TAG=sha-1",
			keys:    []string{"IMAGE_TAG"},
			want:    "SECRET=new\nIMAGE_TAG=sha-1",
		},
		{
			name:    "key missing remotely is simply not added",
			managed: "A=1",
			remote:  "A=1",
			keys:    []string{"IMAGE_TAG"},
			want:    "A=1",
		},
		{
			name:    "empty managed env",
			managed: "",
			remote:  "A=1\nIMAGE_TAG=sha-1",
			keys:    []string{"IMAGE_TAG"},
			want:    "IMAGE_TAG=sha-1",
		},
		{
			name:    "heredoc trailing newline does not leave a blank line",
			managed: "A=1\nB=2\n",
			remote:  "IMAGE_TAG=sha-1\n",
			keys:    []string{"IMAGE_TAG"},
			want:    "A=1\nB=2\nIMAGE_TAG=sha-1",
		},
		{
			name:    "remote value wins over a managed definition",
			managed: "A=1\nIMAGE_TAG=from-config",
			remote:  "IMAGE_TAG=from-ci",
			keys:    []string{"IMAGE_TAG"},
			want:    "A=1\nIMAGE_TAG=from-ci",
		},
		{
			name:    "several keys keep the remote order",
			managed: "A=1",
			remote:  "WORKER_TAG=sha-2\nA=0\nIMAGE_TAG=sha-1\r\n",
			keys:    []string{"IMAGE_TAG", "WORKER_TAG"},
			want:    "A=1\nWORKER_TAG=sha-2\nIMAGE_TAG=sha-1",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mergeUnmanagedEnv(c.managed, c.remote, c.keys); got != c.want {
				t.Errorf("mergeUnmanagedEnv = %q, want %q", got, c.want)
			}
		})
	}
}
