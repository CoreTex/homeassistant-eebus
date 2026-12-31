package eebus

import (
	"math"
	"slices"
	"testing"

	spineapi "github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/spine"
	"github.com/enbility/spine-go/util"
)

func TestOutdoorTemperature(t *testing.T) {
	const (
		degC, degF, kelvin = model.UnitOfMeasurementTypedegC, model.UnitOfMeasurementTypedegF, model.UnitOfMeasurementTypeK
		outside, room      = model.ScopeTypeTypeOutsideAirTemperature, model.ScopeTypeTypeRoomAirTemperature
		ok, faulty         = model.MeasurementValueStateTypeNormal, model.MeasurementValueStateTypeError
	)
	for name, tc := range map[string]struct {
		scope model.ScopeTypeType
		unit  model.UnitOfMeasurementType
		value *float64
		state model.MeasurementValueStateType
		want  *float64
	}{
		"celsius":              {outside, degC, ptr(-7.5), ok, ptr(-7.5)},
		"zero":                 {outside, degC, ptr(0.0), ok, ptr(0.0)},
		"fahrenheit":           {outside, degF, ptr(50.0), ok, ptr(10.0)},
		"kelvin":               {outside, kelvin, ptr(283.15), ok, ptr(10.0)},
		"faulty with value":    {outside, degC, ptr(99.0), faulty, nil},
		"faulty without value": {outside, degC, nil, faulty, nil},
		"other scope ignored":  {room, degC, ptr(21.0), ok, ptr(5.0)},
	} {
		t.Run(name, func(t *testing.T) {
			m := newRealManager(t, nil)
			device := spine.NewDeviceRemote(m.svc.LocalDevice(), skiInverter, nil)
			sensor := spine.NewEntityRemote(device, model.EntityTypeTypeTemperatureSensor, []model.AddressEntityType{5})
			feature := spine.NewFeatureRemote(1, sensor, model.FeatureTypeTypeMeasurement, model.RoleTypeServer)
			sensor.AddFeature(feature)
			device.AddEntity(sensor)

			report := func(scope model.ScopeTypeType, unit model.UnitOfMeasurementType, value *float64, state model.MeasurementValueStateType) {
				id := util.Ptr(model.MeasurementIdType(0))
				item := model.MeasurementDataType{MeasurementId: id, ValueState: &state}
				if value != nil {
					item.Value = model.NewScaledNumberType(*value)
				}
				data := &model.MeasurementListDataType{MeasurementData: []model.MeasurementDataType{item}}
				_, _ = feature.UpdateData(true, model.FunctionTypeMeasurementDescriptionListData, &model.MeasurementDescriptionListDataType{
					MeasurementDescriptionData: []model.MeasurementDescriptionDataType{{
						MeasurementId: id, MeasurementType: util.Ptr(model.MeasurementTypeTypeTemperature),
						CommodityType: util.Ptr(model.CommodityTypeTypeAir), ScopeType: &scope, Unit: &unit,
					}},
				}, nil, nil)
				_, _ = feature.UpdateData(true, model.FunctionTypeMeasurementListData, data, nil, nil)
				m.mot.HandleEvent(spineapi.EventPayload{
					Ski: skiInverter, Device: device, Entity: sensor, Data: data,
					EventType: spineapi.EventTypeDataChange, ChangeType: spineapi.ElementChangeUpdate,
				})
			}
			report(outside, degC, ptr(5.0), ok) // a previous good value
			report(tc.scope, tc.unit, tc.value, tc.state)

			d := m.store.Snapshot().Devices[skiInverter]
			if d.Outdoor == nil || !slices.Contains(d.UseCases, ucMOT) {
				t.Fatalf("outdoor temperature not reported: %+v", d)
			}
			got := d.Outdoor.TemperatureC
			// tolerance: NewScaledNumberType truncates decimals
			if (got == nil) != (tc.want == nil) || got != nil && math.Abs(*got-*tc.want) > 0.02 {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
