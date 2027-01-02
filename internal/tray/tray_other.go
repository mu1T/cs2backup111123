//go:build !windows

package tray

type noopTray struct{}

func (noopTray) Stop() {}

// Start is a no-op stub on non-Windows platforms.
func Start(_ Options) (Controller, error) {
	return noopTray{}, nil
}

func registerItemsForTest(items []MenuItem, dispatch *menuDispatchTable, parentDisabled bool) {
	for _, item := range items {
		if item.Separator {
			continue
		}
		effective := item
		if parentDisabled {
			effective.Disabled = true
		}
		if len(effective.SubMenu) > 0 {
			registerItemsForTest(effective.SubMenu, dispatch, effective.Disabled)
			continue
		}
		dispatch.register(effective)
	}
}

func buildPopupMenuForTest(items []MenuItem) (*menuDispatchTable, error) {
	dispatch := newMenuDispatchTable()
	registerItemsForTest(items, dispatch, false)
	return dispatch, nil
}
