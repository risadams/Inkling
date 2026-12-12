//go:build windows

package defaultmail

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// On Windows an app can't make itself the default: it says, for the user alone, that it
// handles mailto:, and the user chooses it in Settings, which Inkling opens at Default apps.
const (
	progID       = "Inkling.mailto"
	clientKey    = `Software\Clients\Mail\Inkling`
	capabilities = clientKey + `\Capabilities`
	userChoice   = `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\mailto\UserChoice`
)

func here() system {
	return system{is: isDefault, make: register, how: "Windows has you choose Inkling for email in its Settings, under Default apps, which this opens."}
}

func isDefault() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, userChoice, registry.QUERY_VALUE)
	if err != nil {
		return false, nil // nothing chosen: Windows' own default
	}
	defer func() { _ = k.Close() }()
	id, _, err := k.GetStringValue("ProgId")
	if err != nil {
		return false, err
	}
	return id == progID, nil
}

// register says Inkling handles mailto:, for the user alone (HKEY_CURRENT_USER: nothing
// needs an administrator), then opens Settings for the user to choose it.
func register() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	open := fmt.Sprintf(`"%s" "%%1"`, exe)
	values := []struct{ key, name, value string }{
		{`Software\Classes\` + progID, "", "Inkling: a message to write"},
		{`Software\Classes\` + progID + `\DefaultIcon`, "", exe + ",0"},
		{`Software\Classes\` + progID + `\shell\open\command`, "", open},
		{clientKey, "", "Inkling"},
		{clientKey + `\shell\open\command`, "", fmt.Sprintf(`"%s"`, exe)},
		{capabilities, "ApplicationName", "Inkling"},
		{capabilities, "ApplicationDescription", "A desktop mail and calendar client that keeps to itself."},
		{capabilities + `\URLAssociations`, "mailto", progID},
		{`Software\RegisteredApplications`, "Inkling", capabilities},
	}
	for _, v := range values {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, v.key, registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("telling Windows Inkling handles email: %w", err)
		}
		err = k.SetStringValue(v.name, v.value)
		_ = k.Close()
		if err != nil {
			return fmt.Errorf("telling Windows Inkling handles email: %w", err)
		}
	}
	return shellOpen("ms-settings:defaultapps?registeredAppUser=Inkling")
}

// shellOpen opens a Settings page by its ms-settings: address: on this computer, not the
// network.
func shellOpen(address string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}
