package main

import "golang.org/x/sys/windows/registry"

// notificationsSwitchedOff reports whether Windows has been told not to show notifications
// from the app with this ID. Windows then drops them without a word, and Wails' own check says
// yes on Windows whatever the settings are, so Inkling reads the switches itself.
func notificationsSwitchedOff(appID string) bool {
	const windows = `Software\Microsoft\Windows\CurrentVersion\`
	// Settings > System > Notifications: the switch at the top of the page.
	if on, set := registryNumber(registry.CURRENT_USER, windows+`PushNotifications`, "ToastEnabled"); set && on == 0 {
		return true
	}
	// The same page: the switch beside the app's name. It appears once the app has notified.
	if on, set := registryNumber(registry.CURRENT_USER, windows+`Notifications\Settings\`+appID, "Enabled"); set && on == 0 {
		return true
	}
	// The policy "Turn off toast notifications", for the user or for the machine.
	const policy = `Software\Policies\Microsoft\Windows\CurrentVersion\PushNotifications`
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if off, set := registryNumber(root, policy, "NoToastApplicationNotification"); set && off == 1 {
			return true
		}
	}
	return false
}

// registryNumber reads a number from the registry, and reports whether it was there.
func registryNumber(root registry.Key, path, name string) (value uint64, set bool) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer func() { _ = key.Close() }()
	value, _, err = key.GetIntegerValue(name)
	return value, err == nil
}
