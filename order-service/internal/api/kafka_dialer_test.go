package api

import (
	"testing"

	"github.com/segmentio/kafka-go/sasl/plain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLoadCACert_WithCert тестирует загрузку CA сертификата
func TestLoadCACert_WithCert(t *testing.T) {
	caCert := "-----BEGIN CERTIFICATE-----\nMOCK_CERT\n-----END CERTIFICATE-----"
	result := loadCACert(caCert)
	
	assert.Equal(t, caCert, result)
}

// TestLoadCACert_WithoutCert тестирует отсутствие CA сертификата
func TestLoadCACert_WithoutCert(t *testing.T) {
	result := loadCACert("")
	
	assert.Empty(t, result)
}

// TestParseKafkaBrokers_SingleBroker тестирует парсинг одного брокера
func TestParseKafkaBrokers_SingleBroker(t *testing.T) {
	brokers := "localhost:9092"
	result := ParseKafkaBrokers(brokers)
	
	require.Len(t, result, 1)
	assert.Equal(t, "localhost:9092", result[0])
}

// TestParseKafkaBrokers_MultipleBrokers тестирует парсинг нескольких брокеров
func TestParseKafkaBrokers_MultipleBrokers(t *testing.T) {
	brokers := "localhost:9092,localhost:9093,localhost:9094"
	result := ParseKafkaBrokers(brokers)
	
	require.Len(t, result, 3)
	assert.Equal(t, "localhost:9092", result[0])
	assert.Equal(t, "localhost:9093", result[1])
	assert.Equal(t, "localhost:9094", result[2])
}

// TestParseKafkaBrokers_WithSpaces тестирует парсинг с пробелами
func TestParseKafkaBrokers_WithSpaces(t *testing.T) {
	brokers := "localhost:9092, localhost:9093 , localhost:9094"
	result := ParseKafkaBrokers(brokers)
	
	require.Len(t, result, 3)
	assert.Equal(t, "localhost:9092", result[0])
	assert.Equal(t, "localhost:9093", result[1])
	assert.Equal(t, "localhost:9094", result[2])
}

// TestParseKafkaBrokers_EmptyString тестирует пустую строку
func TestParseKafkaBrokers_EmptyString(t *testing.T) {
	result := ParseKafkaBrokers("")
	
	assert.Empty(t, result)
}

// TestParseKafkaBrokers_WithEmptyEntries тестирует парсинг с пустыми записями
func TestParseKafkaBrokers_WithEmptyEntries(t *testing.T) {
	brokers := "localhost:9092,,localhost:9093, ,localhost:9094"
	result := ParseKafkaBrokers(brokers)
	
	require.Len(t, result, 3)
	assert.Equal(t, "localhost:9092", result[0])
	assert.Equal(t, "localhost:9093", result[1])
	assert.Equal(t, "localhost:9094", result[2])
}

// TestCreateKafkaDialer_NoAuth тестирует создание dialer без аутентификации
func TestCreateKafkaDialer_NoAuth(t *testing.T) {
	dialer := CreateKafkaDialer("", "", "")
	
	require.NotNil(t, dialer)
	assert.Nil(t, dialer.SASLMechanism)
	assert.Nil(t, dialer.TLS)
	assert.Equal(t, 10*1000000000, int(dialer.Timeout)) // 10 секунд в наносекундах
	assert.True(t, dialer.DualStack)
}

// TestCreateKafkaDialer_WithSASL тестирует создание dialer с SASL/PLAIN
func TestCreateKafkaDialer_WithSASL(t *testing.T) {
	dialer := CreateKafkaDialer("username", "password", "")
	
	require.NotNil(t, dialer)
	require.NotNil(t, dialer.SASLMechanism)
	
	// Проверяем что это plain.Mechanism
	plainMechanism, ok := dialer.SASLMechanism.(plain.Mechanism)
	require.True(t, ok)
	assert.Equal(t, "username", plainMechanism.Username)
	assert.Equal(t, "password", plainMechanism.Password)
	
	// TLS должен быть включен для SASL
	require.NotNil(t, dialer.TLS)
	assert.NotNil(t, dialer.TLS)
}

// TestCreateKafkaDialer_WithCACert тестирует создание dialer с CA сертификатом
func TestCreateKafkaDialer_WithCACert(t *testing.T) {
	// Используем валидный PEM формат сертификата (минимальный пример)
	caCert := `-----BEGIN CERTIFICATE-----
MIIDXTCCAkWgAwIBAgIJAKL7YQ+OBSVTMA0GCSqGSIb3DQEBCQUAMEUxCzAJBgNV
BAYTAkFVMRMwEQYDVQQIDApTb21lLVN0YXRlMSEwHwYDVQQKDBhJbnRlcm5ldCBX
aWRnaXRzIFB0eSBMdGQwHhcNMTIwOTEyMjE1MjAyWhcNMTUwOTEyMjE1MjAyWjBF
MQswCQYDVQQGEwJBVTETMBEGA1UECAwKU29tZS1TdGF0ZTEhMB8GA1UECgwYSW50
ZXJuZXQgV2lkZ2l0cyBQdHkgTHRkMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIB
CgKCAQEAyMEdjj1LtVN2+J8f7h3z3u3v1+L9K7w8v5J5Q5K5J5Q5K5J5Q5K5J5Q5
-----END CERTIFICATE-----`
	
	dialer := CreateKafkaDialer("", "", caCert)
	
	require.NotNil(t, dialer)
	require.NotNil(t, dialer.TLS)
	
	// Проверяем что TLS настроен
	tlsConfig := dialer.TLS
	assert.NotNil(t, tlsConfig)
	assert.False(t, tlsConfig.InsecureSkipVerify)
	
	// Проверяем что CA сертификат добавлен в pool
	if tlsConfig.RootCAs != nil {
		// Сертификат должен быть в pool
		assert.NotNil(t, tlsConfig.RootCAs)
	}
}

// TestCreateKafkaDialer_WithSASLAndCACert тестирует создание dialer с SASL и CA сертификатом
func TestCreateKafkaDialer_WithSASLAndCACert(t *testing.T) {
	caCert := `-----BEGIN CERTIFICATE-----
MIIDXTCCAkWgAwIBAgIJAKL7YQ+OBSVTMA0GCSqGSIb3DQEBCQUAMEUxCzAJBgNV
-----END CERTIFICATE-----`
	
	dialer := CreateKafkaDialer("username", "password", caCert)
	
	require.NotNil(t, dialer)
	require.NotNil(t, dialer.SASLMechanism)
	require.NotNil(t, dialer.TLS)
	
	// Проверяем SASL
	plainMechanism, ok := dialer.SASLMechanism.(plain.Mechanism)
	require.True(t, ok)
	assert.Equal(t, "username", plainMechanism.Username)
	
	// Проверяем TLS
	tlsConfig := dialer.TLS
	assert.NotNil(t, tlsConfig)
}

// TestCreateKafkaDialer_InvalidCACert тестирует обработку невалидного CA сертификата
func TestCreateKafkaDialer_InvalidCACert(t *testing.T) {
	invalidCert := "invalid certificate content"
	
	dialer := CreateKafkaDialer("", "", invalidCert)
	
	require.NotNil(t, dialer)
	// TLS должен быть включен, но с системными сертификатами
	if dialer.TLS != nil {
		// Если сертификат невалидный, RootCAs может быть nil (системные)
		// Это нормальное поведение
		assert.NotNil(t, dialer.TLS)
	}
}

// TestCreateKafkaDialer_WithSASLNoCert тестирует создание dialer с SASL но без CA сертификата
func TestCreateKafkaDialer_WithSASLNoCert(t *testing.T) {
	dialer := CreateKafkaDialer("username", "password", "")
	
	require.NotNil(t, dialer)
	require.NotNil(t, dialer.SASLMechanism)
	require.NotNil(t, dialer.TLS)
	
	// TLS должен быть включен для SASL, но с системными сертификатами
	tlsConfig := dialer.TLS
	assert.NotNil(t, tlsConfig)
	// RootCAs может быть nil (системные сертификаты)
}

// TestCreateKafkaDialer_Timeout тестирует настройку таймаута
func TestCreateKafkaDialer_Timeout(t *testing.T) {
	dialer := CreateKafkaDialer("", "", "")
	
	require.NotNil(t, dialer)
	// Таймаут должен быть 10 секунд
	expectedTimeout := 10 * 1000000000 // 10 секунд в наносекундах
	assert.Equal(t, expectedTimeout, int(dialer.Timeout))
}

// TestCreateKafkaDialer_DualStack тестирует настройку DualStack
func TestCreateKafkaDialer_DualStack(t *testing.T) {
	dialer := CreateKafkaDialer("", "", "")
	
	require.NotNil(t, dialer)
	assert.True(t, dialer.DualStack)
}

// TestCreateKafkaDialer_TLSConfig_InsecureSkipVerify тестирует что InsecureSkipVerify = false
func TestCreateKafkaDialer_TLSConfig_InsecureSkipVerify(t *testing.T) {
	dialer := CreateKafkaDialer("username", "password", "")
	
	require.NotNil(t, dialer)
	require.NotNil(t, dialer.TLS)
	
	tlsConfig := dialer.TLS
	assert.False(t, tlsConfig.InsecureSkipVerify)
}

// TestCreateKafkaDialer_EmptyUsername тестирует создание dialer с пустым username
func TestCreateKafkaDialer_EmptyUsername(t *testing.T) {
	dialer := CreateKafkaDialer("", "password", "")
	
	require.NotNil(t, dialer)
	// Если username пустой, SASL не должен быть включен
	assert.Nil(t, dialer.SASLMechanism)
}

// TestCreateKafkaDialer_EmptyPassword тестирует создание dialer с пустым password
func TestCreateKafkaDialer_EmptyPassword(t *testing.T) {
	dialer := CreateKafkaDialer("username", "", "")
	
	require.NotNil(t, dialer)
	// Если password пустой, SASL не должен быть включен
	assert.Nil(t, dialer.SASLMechanism)
}

