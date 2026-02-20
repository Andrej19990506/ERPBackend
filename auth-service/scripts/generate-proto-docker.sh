#!/bin/bash

# Скрипт для генерации proto кода через Docker

echo "🔧 Генерация proto кода через Docker..."

# Используем официальный образ protoc
docker run --rm \
  -v "$(pwd):/workspace" \
  -w /workspace \
  namely/protoc-all:1.51_1 \
  -d proto \
  -l go \
  --go-source-relative \
  --go-grpc-source-relative

echo "✅ Генерация завершена!"

