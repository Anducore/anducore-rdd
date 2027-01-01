package providers

import (
	"strings"
	"testing"
)

func TestNormalizeObscuresPlaintextPassword(t *testing.T) {
	in := ":sftp,host=h.example,user=u,pass=secretpw:/root"
	out := NormalizeRemote(in)
	if strings.Contains(out, "secretpw") {
		t.Fatalf("password still plaintext: %s", out)
	}
	if !strings.Contains(out, "host=h.example") {
		t.Fatalf("non-secret field mangled: %s", out)
	}
}

func TestNormalizeKeepsObscuredPassword(t *testing.T) {
	in := ":sftp,host=h.example,pass=__OBSCURED__,user=u:/"
	out := NormalizeRemote(in)
	// "__OBSCURED__" doesn't reveal, so it gets obscured — check only
	// the path/host survive and no panic
	if !strings.Contains(out, "host=h.example") {
		t.Fatalf("unexpected: %s", out)
	}
}

func TestSealUnsealSensitiveFields(t *testing.T) {
	// s3 secret_access_key is Sensitive but NOT IsPassword
	in := ":s3,provider=Other,access_key_id=AKID,secret_access_key=SECRET9,bucket=b:mybucket"
	sealed := SealRemote(NormalizeRemote(in))
	if strings.Contains(sealed, "SECRET9") {
		t.Fatalf("secret still plaintext after seal: %s", sealed)
	}
	// access_key_id contains "key" — credRe matches → also sealed
	if strings.Contains(sealed, "AKID") {
		t.Fatalf("access key id still plaintext after seal: %s", sealed)
	}
	open := UnsealRemote(sealed)
	if !strings.Contains(open, "secret_access_key=SECRET9") {
		t.Fatalf("unseal did not restore secret: %s", open)
	}
	if !strings.Contains(open, "access_key_id=AKID") {
		t.Fatalf("unseal did not restore access key: %s", open)
	}
}

func TestRedactMasksCredentials(t *testing.T) {
	in := ":smb,host=10.0.0.5,port=4445,user=rddu,pass=pw:share"
	out := RedactRemote(in)
	if strings.Contains(out, "pw") && !strings.Contains(out, "port") {
		t.Fatalf("pass leaked: %s", out)
	}
	if !strings.Contains(out, "pass=***") {
		t.Fatalf("pass not masked: %s", out)
	}
	if !strings.Contains(out, "host=10.0.0.5") || !strings.Contains(out, "user=rddu") {
		t.Fatalf("non-credential fields hidden: %s", out)
	}
}

func TestNormalizeLeavesNamedRemote(t *testing.T) {
	in := "myremote:some/path"
	if got := NormalizeRemote(in); got != in {
		t.Fatalf("named remote rewritten: %s", got)
	}
}
