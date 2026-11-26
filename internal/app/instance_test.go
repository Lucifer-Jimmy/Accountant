package app

import (
	"regexp"
	"testing"
)

func TestInstanceID(t *testing.T) {
	a := instanceID(`D:\Accountant`)
	if b := instanceID(`d:\accountant\`); b != a {
		t.Errorf("same folder in another case or with a trailing slash gave %q and %q", a, b)
	}
	if c := instanceID(`D:\Accountant-Test`); c == a {
		t.Errorf("different folders share the instance ID %q", a)
	}
	// Wails builds a mutex name and a window class name from the ID.
	if !regexp.MustCompile(`^[a-z0-9.]+$`).MatchString(a) {
		t.Errorf("instance ID %q contains characters other than letters, digits and dots", a)
	}
}
