package geo

import (
	"math"
	"testing"
)

func TestHaversineDistance(t *testing.T) {
	tests := []struct {
		name     string
		lat1     float64
		lon1     float64
		lat2     float64
		lon2     float64
		expected float64 // примерное расстояние в метрах
		tolerance float64 // допустимая погрешность в метрах
	}{
		{
			name:      "Минск - Москва",
			lat1:      53.9045,
			lon1:      27.5615,
			lat2:      55.7558,
			lon2:      37.6173,
			expected:  675000, // ~675 км
			tolerance:  10000,  // ±10 км
		},
		{
			name:      "Одна точка",
			lat1:      53.9045,
			lon1:      27.5615,
			lat2:      53.9045,
			lon2:      27.5615,
			expected:  0,
			tolerance:  1,
		},
		{
			name:      "Короткое расстояние",
			lat1:      53.9045,
			lon1:      27.5615,
			lat2:      53.9145,
			lon2:      27.5715,
			expected:  1400, // ~1.4 км
			tolerance:  100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := HaversineDistance(tt.lat1, tt.lon1, tt.lat2, tt.lon2)
			diff := math.Abs(result - tt.expected)
			if diff > tt.tolerance {
				t.Errorf("HaversineDistance() = %v, expected ~%v (tolerance: %v), diff: %v",
					result, tt.expected, tt.tolerance, diff)
			}
		})
	}
}

func TestVincentyDistance(t *testing.T) {
	tests := []struct {
		name     string
		lat1     float64
		lon1     float64
		lat2     float64
		lon2     float64
		expected float64
		tolerance float64
	}{
		{
			name:      "Минск - Москва",
			lat1:      53.9045,
			lon1:      27.5615,
			lat2:      55.7558,
			lon2:      37.6173,
			expected:  675000,
			tolerance:  5000, // Vincenty точнее, меньшая погрешность
		},
		{
			name:      "Одна точка",
			lat1:      53.9045,
			lon1:      27.5615,
			lat2:      53.9045,
			lon2:      27.5615,
			expected:  0,
			tolerance:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := VincentyDistance(tt.lat1, tt.lon1, tt.lat2, tt.lon2)
			if err != nil {
				t.Errorf("VincentyDistance() error = %v", err)
				return
			}
			diff := math.Abs(result - tt.expected)
			if diff > tt.tolerance {
				t.Errorf("VincentyDistance() = %v, expected ~%v (tolerance: %v), diff: %v",
					result, tt.expected, tt.tolerance, diff)
			}
		})
	}
}

func TestCalculateDistance(t *testing.T) {
	// Проверяем, что CalculateDistance работает
	lat1, lon1 := 53.9045, 27.5615
	lat2, lon2 := 55.7558, 37.6173

	result := CalculateDistance(lat1, lon1, lat2, lon2)
	if result <= 0 {
		t.Errorf("CalculateDistance() = %v, expected > 0", result)
	}

	// Проверяем невалидные координаты
	invalid := CalculateDistance(100, 200, lat2, lon2)
	if invalid != math.MaxFloat64 {
		t.Errorf("CalculateDistance() with invalid coords = %v, expected MaxFloat64", invalid)
	}
}

func TestIsValidCoordinate(t *testing.T) {
	tests := []struct {
		name string
		lat  float64
		lon  float64
		want bool
	}{
		{"Valid", 53.9045, 27.5615, true},
		{"Invalid lat > 90", 91, 27.5615, false},
		{"Invalid lat < -90", -91, 27.5615, false},
		{"Invalid lon > 180", 53.9045, 181, false},
		{"Invalid lon < -180", 53.9045, -181, false},
		{"Edge case: 90, 180", 90, 180, true},
		{"Edge case: -90, -180", -90, -180, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsValidCoordinate(tt.lat, tt.lon); got != tt.want {
				t.Errorf("IsValidCoordinate() = %v, want %v", got, tt.want)
			}
		})
	}
}

