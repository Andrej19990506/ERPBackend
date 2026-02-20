// Atlas configuration for technologist-service
// Documentation: https://atlasgo.io/guides/gorm

// Data source для подключения к БД
data "external_schema" "gorm" {
  program = [
    "go",
    "run",
    "-mod=mod",
    "ariga.io/atlas-provider-gorm",
    "load",
    "--path", "internal/models",
    "--dialect", "postgres",
  ]
}

// Окружение для локальной разработки
env "local" {
  src = data.external_schema.gorm.url
  url = "postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable&search_path=technologist"
  dev = "docker://postgres/15/dev?search_path=technologist"
  migration {
    dir = "file://migrations"
  }
  format {
    migrate {
      diff = "{{ sql . \"  \" }}"
    }
  }
}

// Окружение для staging
env "staging" {
  src = data.external_schema.gorm.url
  url = env("STAGING_DATABASE_URL")
  dev = "docker://postgres/15/dev?search_path=technologist"
  migration {
    dir = "file://migrations"
  }
}

// Окружение для production
env "production" {
  src = data.external_schema.gorm.url
  url = env("PRODUCTION_DATABASE_URL")
  dev = "docker://postgres/15/dev?search_path=technologist"
  migration {
    dir = "file://migrations"
  }
}

