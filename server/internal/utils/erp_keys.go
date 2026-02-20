package utils

// ERPActiveSetKey возвращает ключ set активных заказов для филиала.
// branchID == "" → "erp:orders:active" (обратная совместимость, один общий пул).
func ERPActiveSetKey(branchID string) string {
	if branchID == "" {
		return "erp:orders:active"
	}
	return "erp:orders:active:" + branchID
}

// ERPPendingSetKey возвращает ключ set отложенных заказов (по слотам).
// Пока один общий set; при активации branch_id берётся из заказа в Redis.
func ERPPendingSetKey(_ string) string {
	return "erp:orders:pending_slots"
}
