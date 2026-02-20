package geo

import (
	"math"
)

const (
	// EarthRadius в метрах (WGS84)
	EarthRadius = 6371000.0
)

// HaversineDistance вычисляет расстояние между двумя точками по формуле Haversine
// Возвращает расстояние в метрах
// Точность: ~0.5% для расстояний до 1000км
func HaversineDistance(lat1, lon1, lat2, lon2 float64) float64 {
	// Конвертируем градусы в радианы
	lat1Rad := lat1 * math.Pi / 180
	lon1Rad := lon1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	lon2Rad := lon2 * math.Pi / 180

	// Разница координат
	dLat := lat2Rad - lat1Rad
	dLon := lon2Rad - lon1Rad

	// Формула Haversine
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	// Расстояние в метрах
	return EarthRadius * c
}

// VincentyDistance вычисляет расстояние между двумя точками по формуле Vincenty
// Более точный алгоритм, учитывающий эллипсоидность Земли
// Точность: ~0.1% для любых расстояний
// Возвращает расстояние в метрах
func VincentyDistance(lat1, lon1, lat2, lon2 float64) (float64, error) {
	// Параметры эллипсоида WGS84
	a := 6378137.0              // Большая полуось
	f := 1.0 / 298.257223563    // Сжатие
	b := (1 - f) * a            // Малая полуось

	// Конвертируем в радианы
	lat1Rad := lat1 * math.Pi / 180
	lon1Rad := lon1 * math.Pi / 180
	lat2Rad := lat2 * math.Pi / 180
	lon2Rad := lon2 * math.Pi / 180

	// Разница долгот
	L := lon2Rad - lon1Rad

	// Вычисляем U1 и U2
	U1 := math.Atan((1 - f) * math.Tan(lat1Rad))
	U2 := math.Atan((1 - f) * math.Tan(lat2Rad))

	sinU1 := math.Sin(U1)
	cosU1 := math.Cos(U1)
	sinU2 := math.Sin(U2)
	cosU2 := math.Cos(U2)

	lambda := L
	lambdaP := 2 * math.Pi
	iterLimit := 100

	var sinLambda, cosLambda, sinSigma, cosSigma, sigma, sinAlpha, cos2Alpha, cos2SigmaM, C float64
	var i int

	for i = 0; i < iterLimit; i++ {
		sinLambda = math.Sin(lambda)
		cosLambda = math.Cos(lambda)
		sinSigma = math.Sqrt((cosU2*sinLambda)*(cosU2*sinLambda) +
			(cosU1*sinU2-sinU1*cosU2*cosLambda)*(cosU1*sinU2-sinU1*cosU2*cosLambda))

		if sinSigma == 0 {
			return 0, nil // Совпадающие точки
		}

		cosSigma = sinU1*sinU2 + cosU1*cosU2*cosLambda
		sigma = math.Atan2(sinSigma, cosSigma)
		sinAlpha = cosU1 * cosU2 * sinLambda / sinSigma
		cos2Alpha = 1 - sinAlpha*sinAlpha
		cos2SigmaM = cosSigma - 2*sinU1*sinU2/cos2Alpha

		if math.IsNaN(cos2SigmaM) {
			cos2SigmaM = 0 // Экваториальная линия
		}

		C = f / 16 * cos2Alpha * (4 + f*(4-3*cos2Alpha))
		lambdaP = lambda
		lambda = L + (1-C)*f*sinAlpha*(sigma+C*sinSigma*(cos2SigmaM+C*cosSigma*(-1+2*cos2SigmaM*cos2SigmaM)))

		if math.Abs(lambda-lambdaP) < 1e-12 {
			break
		}
	}

	if i == iterLimit {
		// Не сошлось, используем Haversine как fallback
		return HaversineDistance(lat1, lon1, lat2, lon2), nil
	}

	u2 := cos2Alpha * (a*a - b*b) / (b * b)
	A := 1 + u2/16384*(4096+u2*(-768+u2*(320-175*u2)))
	B := u2 / 1024 * (256 + u2*(-128+u2*(74-47*u2)))
	deltaSigma := B * sinSigma * (cos2SigmaM + B/4*(cosSigma*(-1+2*cos2SigmaM*cos2SigmaM)-
		B/6*cos2SigmaM*(-3+4*sinSigma*sinSigma)*(-3+4*cos2SigmaM*cos2SigmaM)))

	s := b * A * (sigma - deltaSigma)

	return s, nil
}

// CalculateDistance выбирает оптимальный алгоритм и вычисляет расстояние
// Использует Vincenty для максимальной точности, с fallback на Haversine
func CalculateDistance(lat1, lon1, lat2, lon2 float64) float64 {
	// Валидация координат
	if !IsValidCoordinate(lat1, lon1) || !IsValidCoordinate(lat2, lon2) {
		return math.MaxFloat64 // Невалидные координаты
	}

	// Используем Vincenty для максимальной точности
	distance, err := VincentyDistance(lat1, lon1, lat2, lon2)
	if err != nil {
		// Fallback на Haversine при ошибке
		return HaversineDistance(lat1, lon1, lat2, lon2)
	}

	return distance
}

// IsValidCoordinate проверяет валидность координат
func IsValidCoordinate(lat, lon float64) bool {
	return lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}

