package services

// NomenclatureServiceInterface - интерфейс для работы с номенклатурой
// Позволяет использовать как старый NomenclatureService (прямой доступ к БД), так и новый NomenclatureAdapter (HTTP клиент)
type NomenclatureServiceInterface interface {
	CreateOrUpdateItem(
		nomenclatureID *string,
		name string,
		categoryID *string,
		baseUnit, inboundUnit, productionUnit string,
		conversionFactor float64,
		inboundUnitDisplay string,
		lastPrice float64,
		isActive bool,
		uomRuleID *string,
	) (string, error)
}

