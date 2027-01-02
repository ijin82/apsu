package dbus

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	godbus "github.com/godbus/dbus/v5"
)

type dbusInterfaceXML struct {
	Interface struct {
		Methods []struct {
			Name string `xml:"name,attr"`
		} `xml:"method"`
	} `xml:"interface"`
}

func TestDBusInterfaceXMLMatchesServiceMethods(t *testing.T) {
	xmlPath := filepath.Join("..", "..", "..", "gnome-extension", "org.apsu.Daemon.xml")
	data, err := os.ReadFile(xmlPath)
	if err != nil {
		t.Fatalf("failed to read interface XML %s: %v", xmlPath, err)
	}
	var parsed dbusInterfaceXML
	if err := xml.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("failed to parse interface XML: %v", err)
	}

	var xmlMethods []string
	for _, method := range parsed.Interface.Methods {
		xmlMethods = append(xmlMethods, method.Name)
	}

	errorType := reflect.TypeOf(&godbus.Error{})
	serviceType := reflect.TypeOf(&DaemonService{})
	var exportedMethods []string
	for i := 0; i < serviceType.NumMethod(); i++ {
		method := serviceType.Method(i)
		if method.Type.NumOut() > 0 && method.Type.Out(method.Type.NumOut()-1) == errorType {
			exportedMethods = append(exportedMethods, method.Name)
		}
	}

	sort.Strings(xmlMethods)
	sort.Strings(exportedMethods)
	if !reflect.DeepEqual(xmlMethods, exportedMethods) {
		t.Fatalf("D-Bus XML methods = %v, exported service methods = %v", xmlMethods, exportedMethods)
	}
}
