// Package mot implements the EEBUS use case "Monitoring of Outdoor Temperature"
// (MOT) as a Monitoring Appliance. Neither upstream eebus-go nor the fork this
// add-on builds against offers it yet; once it does, this package can go.
package mot

import (
	"errors"

	"github.com/enbility/eebus-go/api"
	"github.com/enbility/eebus-go/features/client"
	"github.com/enbility/eebus-go/usecases/usecase"
	"github.com/enbility/ship-go/logging"
	spineapi "github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
)

const (
	// UseCaseSupportUpdate: the list of remote entities supporting MOT changed.
	UseCaseSupportUpdate api.EventType = "ma-mot-UseCaseSupportUpdate"
	// DataUpdateTemperature: new outdoor temperature data, read it with
	// Temperature.
	DataUpdateTemperature api.EventType = "ma-mot-DataUpdateTemperature"
)

// MOT is the Monitoring Appliance side of the use case.
type MOT struct {
	*usecase.UseCaseBase
}

// NewMOT creates the use case on the local entity; eventCB receives its events.
func NewMOT(localEntity spineapi.EntityLocalInterface, eventCB api.EntityEventCallback) *MOT {
	uc := &MOT{UseCaseBase: usecase.NewUseCaseBase(
		localEntity,
		model.UseCaseActorTypeMonitoringAppliance,
		model.UseCaseNameTypeMonitoringOfOutdoorTemperature,
		"1.0.0",
		"release",
		[]api.UseCaseScenario{{
			Scenario:       model.UseCaseScenarioSupportType(1),
			Mandatory:      true,
			ServerFeatures: []model.FeatureTypeType{model.FeatureTypeTypeMeasurement},
		}},
		eventCB,
		UseCaseSupportUpdate,
		[]model.UseCaseActorType{model.UseCaseActorTypeOutdoorTemperatureSensor},
		[]model.EntityTypeType{model.EntityTypeTypeTemperatureSensor},
		false,
	)}
	_ = localEntity.Device().Events().Subscribe(uc)
	return uc
}

// AddFeatures adds the client feature needed to read measurements.
func (e *MOT) AddFeatures() error {
	if f := e.LocalEntity.GetOrAddFeature(model.FeatureTypeTypeMeasurement, model.RoleTypeClient); f == nil {
		return errors.New("failed to add feature: " + string(model.FeatureTypeTypeMeasurement))
	}
	return nil
}

// HandleEvent processes SPINE events of temperature sensor entities.
func (e *MOT) HandleEvent(payload spineapi.EventPayload) {
	if !e.IsCompatibleEntityType(payload.Entity) {
		return
	}
	if payload.EventType == spineapi.EventTypeEntityChange && payload.ChangeType == spineapi.ElementChangeAdd {
		e.connected(payload.Entity)
		return
	}
	if payload.EventType != spineapi.EventTypeDataChange || payload.ChangeType != spineapi.ElementChangeUpdate {
		return
	}

	switch payload.Data.(type) {
	case *model.MeasurementDescriptionListDataType:
		// descriptions received, now get the values
		if measurement, err := client.NewMeasurement(e.LocalEntity, payload.Entity); err == nil {
			if _, err := measurement.RequestData(nil, nil); err != nil {
				logging.Log().Error(err)
			}
		}
	case *model.MeasurementListDataType:
		// CheckEventPayloadDataForFilter ignores updates without a value, but a
		// sensor may report a fault by its value state only.
		measurement, err := client.NewMeasurement(e.LocalEntity, payload.Entity)
		if err != nil || e.EventCB == nil {
			return
		}
		if descs, err := measurement.GetDescriptionsForFilter(filter()); err == nil && len(descs) > 0 {
			e.EventCB(payload.Ski, payload.Device, payload.Entity, DataUpdateTemperature)
		}
	}
}

// connected subscribes to the measurements of a new entity and requests their
// descriptions.
func (e *MOT) connected(entity spineapi.EntityRemoteInterface) {
	measurement, err := client.NewMeasurement(e.LocalEntity, entity)
	if err != nil {
		return
	}
	if !measurement.HasSubscription() {
		if _, err := measurement.Subscribe(); err != nil {
			logging.Log().Error(err)
		}
	}
	if _, err := measurement.RequestDescriptions(nil, nil); err != nil {
		logging.Log().Error(err)
	}
}

// Temperature returns the outdoor temperature in °C.
//
// It fails with ErrDataNotAvailable if there is no value (yet) and with
// ErrDataInvalid if the sensor marks its value as faulty or out of range.
func (e *MOT) Temperature(entity spineapi.EntityRemoteInterface) (float64, error) {
	if !e.IsCompatibleEntityType(entity) {
		return 0, api.ErrNoCompatibleEntity
	}
	measurement, err := client.NewMeasurement(e.LocalEntity, entity)
	if err != nil {
		return 0, err
	}
	data, err := measurement.GetDataForFilter(filter())
	if err != nil || len(data) == 0 || data[0].MeasurementId == nil {
		return 0, api.ErrDataNotAvailable
	}
	if data[0].ValueState != nil && *data[0].ValueState != model.MeasurementValueStateTypeNormal {
		return 0, api.ErrDataInvalid
	}
	description, err := measurement.GetDescriptionForId(*data[0].MeasurementId)
	if err != nil || description.Unit == nil || data[0].Value == nil {
		return 0, api.ErrDataNotAvailable
	}
	return toCelsius(data[0].Value.GetValue(), *description.Unit)
}

func toCelsius(value float64, unit model.UnitOfMeasurementType) (float64, error) {
	switch unit {
	case model.UnitOfMeasurementTypedegC:
		return value, nil
	case model.UnitOfMeasurementTypedegF:
		return (value - 32) * 5 / 9, nil
	case model.UnitOfMeasurementTypeK:
		return value - 273.15, nil
	default:
		return 0, api.ErrDataInvalid
	}
}

// filter matches the outdoor temperature among the measurements of an entity.
func filter() model.MeasurementDescriptionDataType {
	return model.MeasurementDescriptionDataType{
		MeasurementType: util.Ptr(model.MeasurementTypeTypeTemperature),
		CommodityType:   util.Ptr(model.CommodityTypeTypeAir),
		ScopeType:       util.Ptr(model.ScopeTypeTypeOutsideAirTemperature),
	}
}
