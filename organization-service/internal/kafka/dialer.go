package kafka

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"strings"

	"github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl/plain"
)

// ParseKafkaBrokers парсит строку с адресами брокеров
func ParseKafkaBrokers(brokers string) []string {
	if brokers == "" {
		return []string{}
	}
	parts := strings.Split(brokers, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// CreateKafkaDialer создает dialer для Kafka с поддержкой SASL и TLS
func CreateKafkaDialer(username, password, caCert string) (*kafka.Dialer, error) {
	dialer := &kafka.Dialer{
		Timeout:       10 * 1000000000, // 10 секунд в наносекундах
		DualStack:     true,
	}

	// Если указаны username и password, настраиваем SASL
	if username != "" && password != "" {
		mechanism := plain.Mechanism{
			Username: username,
			Password: password,
		}
		dialer.SASLMechanism = mechanism
	}

	// Если указан CA сертификат, настраиваем TLS
	if caCert != "" {
		caCertPool := x509.NewCertPool()
		if !caCertPool.AppendCertsFromPEM([]byte(caCert)) {
			return nil, fmt.Errorf("failed to parse CA certificate")
		}

		dialer.TLS = &tls.Config{
			RootCAs: caCertPool,
		}
	}

	return dialer, nil
}

