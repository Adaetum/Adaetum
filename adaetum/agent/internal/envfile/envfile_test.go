package envfile

import (
	"os/exec"
	"strings"
	"testing"
)

func TestTheKickstartsAndThePayloadsQuotingAreBothRead(t *testing.T) {
	got, err := Parse([]byte("# comment\n\nA=\"tag:cluster\"\nB=plain\nC=''\nD=with\\ space\\&more\nE=$'two\\nlines\\303\\251\\x41'\nF=\"a\\\"b\\nc\"\nB=last # note\nG=\nH='$(id)`id`'\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"A": "tag:cluster", "B": "last", "C": "", "D": "with space&more", "E": "two\nlinesé" + "A", "F": `a"b\nc`, "G": "", "H": "$(id)`id`"}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s = %q, want %q", key, got[key], value)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %v", got)
	}
}

// The payload is written with the real printf %q, so the reader is checked against it.
func TestItReadsBackWhatBashWrites(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash here")
	}
	for _, value := range []string{"", "simple", "a b", `back\slash`, `"dq" 'sq'`, "$HOME `id` $(id)", "tab\tand\nnewline", "é ü 漢", "!#~*?[]{}|;<>&", " lead and trail ", "a=b=c", "\x1b[31m"} {
		out, err := exec.Command(bash, "-c", `printf 'K=%q\n' "$1"`, "_", value).Output()
		if err != nil {
			t.Fatal(err)
		}
		got, err := Parse(out)
		if err != nil || got["K"] != value {
			t.Errorf("%q was written as %q and read as %q (%v)", value, out, got["K"], err)
		}
	}
}

func TestAnErrorNamesTheLineAndNeverItsContent(t *testing.T) {
	for _, bad := range []string{"OK=1\nhunter2", "OK=1\nexport hunter2=1", "OK=1\nK='hunter2", "OK=1\nK=\"hunter2", "OK=1\nK=$'hunter2", "OK=1\nK=two hunter2", "OK=1\nK=hunter2\\"} {
		_, err := Parse([]byte(bad))
		if err == nil || !strings.Contains(err.Error(), "line 2") || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
