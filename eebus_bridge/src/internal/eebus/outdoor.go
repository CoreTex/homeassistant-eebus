package eebus

import (
	"github.com/CoreTex/homeassistant-eebus/eebus_bridge/internal/mot"
	"github.com/CoreTex/homeassistant-eebus/eebus_bridge/internal/store"

	eebusapi "github.com/enbility/eebus-go/api"
	spineapi "github.com/enbility/spine-go/api"
)

// --- MOT: Monitoring of Outdoor Temperature (outdoor sensor of a heat pump) ---

func (m *Manager) onMOT(_ string, device spineapi.DeviceRemoteInterface, entity spineapi.EntityRemoteInterface, event eebusapi.EventType) {
	if m.mot == nil || device == nil {
		return
	}
	m.noteDevice(device, ucMOT)
	if event != mot.DataUpdateTemperature {
		return
	}
	// A value the sensor marks as faulty must not stay as the last good one.
	var temperature *float64
	if v, err := m.mot.Temperature(entity); err == nil {
		temperature = ptr(v)
	} else {
		m.logger.Debugf("outdoor temperature of %s: %v", device.Ski(), err)
	}
	m.store.Update(func(s *store.State) {
		s.UpdateDevice(device.Ski(), func(d *store.DeviceData) {
			d.Outdoor = &store.OutdoorState{Supported: true, TemperatureC: temperature}
		})
	})
}
