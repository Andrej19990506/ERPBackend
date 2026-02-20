# Proto и gRPC Setup

## ✅ Что настроено:

### 1. Proto файл
- **Файл**: `proto/organization.proto`
- **Сервис**: `OrganizationService` с методами:
  - `GetBranch(branch_id)` - получить филиал по ID
  - `GetBranches(legal_entity_id?)` - получить список филиалов
  - `GetLegalEntity(legal_entity_id)` - получить ИП по ID

### 2. Генерация Go кода

#### В Docker (автоматически):
- Dockerfile генерирует proto файлы в `internal/pb/` при сборке
- Использует `protoc-gen-go` и `protoc-gen-go-grpc`

#### Локально (для разработки):
```powershell
.\scripts\generate-proto.ps1
```

### 3. gRPC сервер

**Файл**: `internal/grpc/organization_server.go`
- Реализует `OrganizationServiceServer`
- Использует сервисы `LegalEntityService` и `BranchService`
- Конвертирует модели в protobuf сообщения

**Запуск**: `cmd/server/main.go`
- Порт gRPC: **50059** (из конфига `GRPC_PORT`)
- Запускается параллельно с HTTP сервером
- Graceful shutdown поддерживается

### 4. Конфигурация

**Переменные окружения**:
- `GRPC_PORT=50059` - порт для gRPC сервера
- `PORT=8090` - порт для HTTP API

### 5. Использование

#### Из других сервисов (например, routing-service):

```go
import (
    "google.golang.org/grpc"
    pb "zephyrvpn/organization-service/internal/pb"
)

// Подключение
conn, err := grpc.Dial("organization-service:50059", grpc.WithInsecure())
if err != nil {
    log.Fatal(err)
}
defer conn.Close()

client := pb.NewOrganizationServiceClient(conn)

// Получить все филиалы
branches, err := client.GetBranches(ctx, &pb.GetBranchesRequest{})
```

## 🔧 Проверка работы

1. **Запустить сервис**:
   ```bash
   docker-compose up organization-service
   ```

2. **Проверить логи**:
   ```
   📡 gRPC Server starting on port 50059
   ```

3. **Тест через gRPC клиент** (например, grpcurl):
   ```bash
   grpcurl -plaintext localhost:50059 list
   grpcurl -plaintext localhost:50059 organization.OrganizationService/GetBranches
   ```

## 📝 Примечания

- Proto файлы генерируются автоматически при сборке Docker образа
- Для локальной разработки используйте `scripts/generate-proto.ps1`
- Сгенерированные файлы в `internal/pb/` можно коммитить или игнорировать (см. `.gitignore`)

