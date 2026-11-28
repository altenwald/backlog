//go:build linux

package desktop

import (
	"fmt"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
	"os"
	"sync"
)

const trayPath = dbus.ObjectPath("/StatusNotifierItem")
const menuPath = dbus.ObjectPath("/MenuBar")
const trayInterface = "org.kde.StatusNotifierItem"
const menuInterface = "com.canonical.dbusmenu"

type trayLinux struct {
	menu  *linuxMenu
	conn  *dbus.Conn
	props *prop.Properties
}

func (t *trayLinux) Activate(x, y int32) *dbus.Error {
	t.menu.mu.RLock()
	fn := t.menu.open
	t.menu.mu.RUnlock()
	if fn != nil {
		fn()
	}
	return nil
}
func (t *trayLinux) SecondaryActivate(x, y int32) *dbus.Error           { return t.Activate(x, y) }
func (t *trayLinux) ContextMenu(x, y int32) *dbus.Error                 { return nil }
func (t *trayLinux) Scroll(delta int32, orientation string) *dbus.Error { return nil }
func (t *trayLinux) Close()                                             { _ = t.conn.Close() }
func (t *trayLinux) Update(s State) {
	t.menu.replace(s)
	t.props.SetMust(trayInterface, "Title", s.Title)
	_ = t.conn.Emit(menuPath, menuInterface+".LayoutUpdated", t.menu.revision, int32(0))
	_ = t.conn.Emit(trayPath, trayInterface+".NewTitle")
}

type menuNode struct {
	ID         int32
	Properties map[string]dbus.Variant
	Children   []dbus.Variant
}
type linuxMenu struct {
	mu       sync.RWMutex
	nodes    map[int32]menuNode
	actions  map[int32]func()
	open     func()
	revision uint32
}

func (m *linuxMenu) replace(s State) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.revision++
	m.nodes = map[int32]menuNode{}
	m.actions = map[int32]func(){}
	if len(s.Items) > 0 {
		m.open = s.Items[0].Action
	}
	next := int32(0)
	var build func(Item) menuNode
	build = func(item Item) menuNode {
		id := next
		next++
		p := map[string]dbus.Variant{"label": dbus.MakeVariant(item.Title), "enabled": dbus.MakeVariant(!item.Disabled), "visible": dbus.MakeVariant(true)}
		if item.Separator {
			p["type"] = dbus.MakeVariant("separator")
		}
		if item.Checked {
			p["toggle-type"] = dbus.MakeVariant("checkmark")
			p["toggle-state"] = dbus.MakeVariant(int32(1))
		}
		if len(item.Image) > 0 {
			p["icon-data"] = dbus.MakeVariant(item.Image)
		}
		node := menuNode{id, p, []dbus.Variant{}}
		if len(item.Children) > 0 {
			p["children-display"] = dbus.MakeVariant("submenu")
			for _, c := range item.Children {
				node.Children = append(node.Children, dbus.MakeVariant(build(c)))
			}
		}
		m.nodes[id] = node
		if !item.Disabled {
			m.actions[id] = item.Action
		}
		return node
	}
	build(Item{Children: s.Items})
}
func (m *linuxMenu) node(id int32) menuNode { return m.nodes[id] }
func (m *linuxMenu) GetLayout(parent, depth int32, names []string) (uint32, menuNode, *dbus.Error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.revision, m.node(parent), nil
}

type menuProperties struct {
	ID         int32
	Properties map[string]dbus.Variant
}

func (m *linuxMenu) GetGroupProperties(ids []int32, names []string) ([]menuProperties, *dbus.Error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(ids) == 0 {
		for id := range m.nodes {
			ids = append(ids, id)
		}
	}
	result := []menuProperties{}
	for _, id := range ids {
		result = append(result, menuProperties{id, m.node(id).Properties})
	}
	return result, nil
}
func (m *linuxMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.node(id).Properties[name]
	if !ok {
		return dbus.MakeVariant(""), dbus.NewError("com.canonical.dbusmenu.Error.PropertyNotFound", nil)
	}
	return v, nil
}
func (m *linuxMenu) Event(id int32, event string, data dbus.Variant, timestamp uint32) *dbus.Error {
	m.mu.RLock()
	fn := m.actions[id]
	m.mu.RUnlock()
	if event == "clicked" && fn != nil {
		fn()
	}
	return nil
}
func (m *linuxMenu) AboutToShow(id int32) (bool, *dbus.Error) { return false, nil }
func Install(icon []byte, initial State) (Tray, bool, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, false, nil
	}
	cleanup := func() { _ = conn.Close() }
	name := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	if _, err = conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
		cleanup()
		return nil, false, err
	}
	menu := &linuxMenu{}
	menu.replace(initial)
	tray := &trayLinux{menu: menu, conn: conn}
	if err = conn.Export(tray, trayPath, trayInterface); err != nil {
		cleanup()
		return nil, false, err
	}

	if err = conn.Export(menu, menuPath, menuInterface); err != nil {
		cleanup()
		return nil, false, err
	}
	tray.props, err = prop.Export(conn, trayPath, prop.Map{trayInterface: {
		"Category": {Value: "ApplicationStatus"}, "Id": {Value: "backlog"}, "Title": {Value: initial.Title}, "Status": {Value: "Active"}, "IconName": {Value: "view-task"}, "ItemIsMenu": {Value: false}, "Menu": {Value: menuPath},
	}})
	if err != nil {
		cleanup()
		return nil, false, err
	}
	_, err = prop.Export(conn, menuPath, prop.Map{menuInterface: {"Version": {Value: uint32(3)}, "TextDirection": {Value: "ltr"}, "Status": {Value: "normal"}, "IconThemePath": {Value: []string{}}}})
	if err != nil {
		cleanup()
		return nil, false, err
	}
	call := conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").Call("org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem", 0, name)
	if call.Err != nil {
		cleanup()
		return nil, false, nil
	}
	return tray, true, nil
}
