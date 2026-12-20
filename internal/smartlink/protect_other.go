//go:build !windows

package smartlink

// Outside Windows the token is stored as is; the file is created with
// mode 0600 (only the user can read it).
func protect(plain []byte) ([]byte, error) { return plain, nil }

func unprotect(enc []byte) ([]byte, error) { return enc, nil }
