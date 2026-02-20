package main

import (
	"log"
	"os"

	"github.com/joho/godotenv"
	"zephyrvpn/server/internal/database"
)

func main() {
	godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("❌ DATABASE_URL not set")
	}

	db, err := database.ConnectPostgres(dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer database.ClosePostgres(db)

	log.Println("🔨 Создание таблицы purchase_orders...")
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS purchase_orders (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			order_number VARCHAR(100) NOT NULL UNIQUE,
			supplier_id UUID NOT NULL,
			branch_id UUID NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'ordered', 'partially_received', 'received', 'cancelled')),
			order_date DATE NOT NULL DEFAULT CURRENT_DATE,
			expected_delivery_date DATE NOT NULL,
			actual_delivery_date DATE,
			total_amount DECIMAL(15,2) NOT NULL DEFAULT 0,
			currency VARCHAR(3) DEFAULT 'RUB',
			payment_terms VARCHAR(255),
			payment_method VARCHAR(50) DEFAULT 'bank',
			created_by VARCHAR(255) NOT NULL,
			approved_by VARCHAR(255),
			received_by VARCHAR(255),
			invoice_id UUID,
			notes TEXT,
			internal_notes TEXT,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			deleted_at TIMESTAMP,
			CONSTRAINT chk_purchase_order_amount_positive CHECK (total_amount >= 0),
			CONSTRAINT chk_purchase_order_dates_valid CHECK (expected_delivery_date >= order_date)
		)
	`); err != nil {
		log.Printf("⚠️ Ошибка создания purchase_orders: %v", err)
	} else {
		log.Println("✅ purchase_orders создана")
	}

	// Индексы для purchase_orders
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_purchase_orders_supplier_id ON purchase_orders(supplier_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_purchase_orders_branch_id ON purchase_orders(branch_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_purchase_orders_status ON purchase_orders(status)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_purchase_orders_expected_delivery_date ON purchase_orders(expected_delivery_date)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_purchase_orders_order_date ON purchase_orders(order_date)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_purchase_orders_deleted_at ON purchase_orders(deleted_at)`)
	log.Println("✅ Индексы purchase_orders созданы")

	log.Println("🔨 Создание таблицы purchase_order_items...")
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS purchase_order_items (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			purchase_order_id UUID NOT NULL,
			nomenclature_id UUID NOT NULL,
			ordered_quantity DECIMAL(10,2) NOT NULL CHECK (ordered_quantity > 0),
			unit VARCHAR(20) NOT NULL DEFAULT 'kg',
			purchase_price_per_unit DECIMAL(10,2) NOT NULL CHECK (purchase_price_per_unit >= 0),
			total_price DECIMAL(15,2) NOT NULL CHECK (total_price >= 0),
			received_quantity DECIMAL(10,2) DEFAULT 0 CHECK (received_quantity >= 0),
			received_total_price DECIMAL(15,2) DEFAULT 0 CHECK (received_total_price >= 0),
			notes TEXT,
			expiry_date DATE,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			CONSTRAINT chk_purchase_order_item_received_valid CHECK (received_quantity <= ordered_quantity),
			CONSTRAINT chk_purchase_order_item_price_positive CHECK (purchase_price_per_unit > 0)
		)
	`); err != nil {
		log.Printf("⚠️ Ошибка создания purchase_order_items: %v", err)
	} else {
		log.Println("✅ purchase_order_items создана")
	}

	db.Exec(`CREATE INDEX IF NOT EXISTS idx_purchase_order_items_order_id ON purchase_order_items(purchase_order_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_purchase_order_items_nomenclature_id ON purchase_order_items(nomenclature_id)`)
	log.Println("✅ Индексы purchase_order_items созданы")

	log.Println("🔨 Создание таблицы procurement_plans...")
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS procurement_plans (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			plan_number VARCHAR(100) NOT NULL UNIQUE,
			branch_id UUID NOT NULL,
			month DATE NOT NULL,
			year INTEGER NOT NULL,
			month_number INTEGER NOT NULL,
			status VARCHAR(50) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'submitted', 'approved', 'executed', 'cancelled')),
			created_by VARCHAR(255) NOT NULL,
			approved_by VARCHAR(255),
			submitted_at TIMESTAMP,
			notes TEXT,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			deleted_at TIMESTAMP,
			CONSTRAINT chk_procurement_plan_month_valid CHECK (month_number >= 1 AND month_number <= 12)
		)
	`); err != nil {
		log.Printf("⚠️ Ошибка создания procurement_plans: %v", err)
	} else {
		log.Println("✅ procurement_plans создана")
	}

	db.Exec(`CREATE INDEX IF NOT EXISTS idx_procurement_plans_branch_id ON procurement_plans(branch_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_procurement_plans_status ON procurement_plans(status)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_procurement_plans_deleted_at ON procurement_plans(deleted_at)`)
	log.Println("✅ Индексы procurement_plans созданы")

	log.Println("🔨 Создание таблицы procurement_plan_items...")
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS procurement_plan_items (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			plan_id UUID NOT NULL,
			nomenclature_id UUID NOT NULL,
			plan_date DATE NOT NULL,
			planned_quantity DECIMAL(10,2) NOT NULL DEFAULT 0 CHECK (planned_quantity >= 0),
			unit VARCHAR(20) NOT NULL DEFAULT 'kg',
			forecasted_quantity DECIMAL(10,2) DEFAULT 0,
			forecast_confidence DECIMAL(5,2) DEFAULT 0,
			predicted_kitchen_load VARCHAR(20),
			last_month_quantity DECIMAL(10,2) DEFAULT 0,
			avg_last_3_months DECIMAL(10,2) DEFAULT 0,
			suggested_supplier_id UUID,
			suggested_price_per_unit DECIMAL(10,2) DEFAULT 0,
			notes TEXT,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		log.Printf("⚠️ Ошибка создания procurement_plan_items: %v", err)
	} else {
		log.Println("✅ procurement_plan_items создана")
	}

	db.Exec(`CREATE INDEX IF NOT EXISTS idx_procurement_plan_items_plan_id ON procurement_plan_items(plan_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_procurement_plan_items_nomenclature_id ON procurement_plan_items(nomenclature_id)`)
	db.Exec(`CREATE INDEX IF NOT EXISTS idx_procurement_plan_items_date ON procurement_plan_items(plan_date)`)
	log.Println("✅ Индексы procurement_plan_items созданы")

	log.Println("🔨 Создание функции обновления updated_at...")
	db.Exec(`
		CREATE OR REPLACE FUNCTION update_purchase_orders_updated_at()
		RETURNS TRIGGER AS $$
		BEGIN
			NEW.updated_at = CURRENT_TIMESTAMP;
			RETURN NEW;
		END;
		$$ LANGUAGE plpgsql
	`)
	log.Println("✅ Функция update_purchase_orders_updated_at создана")

	log.Println("🔨 Создание триггеров...")
	db.Exec(`
		DROP TRIGGER IF EXISTS trigger_update_purchase_orders_updated_at ON purchase_orders;
		CREATE TRIGGER trigger_update_purchase_orders_updated_at
			BEFORE UPDATE ON purchase_orders
			FOR EACH ROW
			EXECUTE FUNCTION update_purchase_orders_updated_at()
	`)

	db.Exec(`
		DROP TRIGGER IF EXISTS trigger_update_purchase_order_items_updated_at ON purchase_order_items;
		CREATE TRIGGER trigger_update_purchase_order_items_updated_at
			BEFORE UPDATE ON purchase_order_items
			FOR EACH ROW
			EXECUTE FUNCTION update_purchase_orders_updated_at()
	`)
	log.Println("✅ Триггеры созданы")

	log.Println("✅ Все таблицы успешно созданы!")
}
