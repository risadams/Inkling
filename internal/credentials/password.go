package credentials

import "fmt"

func passwordName(account string) string { return "imap/password/" + account }

// password is how an app password is kept.
type password struct {
	Secret string `json:"secret"`
}

// PutPassword keeps the app password an account signs in to its IMAP server with, in place of
// any it had (ADR 0015).
func (v Vault) PutPassword(account, secret string) error {
	if !anAccount.MatchString(account) {
		return fmt.Errorf("credentials: %q can't name an account", account)
	}
	if secret == "" {
		return fmt.Errorf("credentials: the password is empty")
	}
	return v.put(passwordName(account), password{secret})
}

// Password returns an account's app password.
func (v Vault) Password(account string) (string, error) {
	if !anAccount.MatchString(account) {
		return "", fmt.Errorf("credentials: %q can't name an account", account)
	}
	var p password
	return p.Secret, v.get(passwordName(account), &p)
}

// DeletePassword forgets an account's app password.
func (v Vault) DeletePassword(account string) error {
	if !anAccount.MatchString(account) {
		return fmt.Errorf("credentials: %q can't name an account", account)
	}
	return v.keys.Delete(passwordName(account))
}
