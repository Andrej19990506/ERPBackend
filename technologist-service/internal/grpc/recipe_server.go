package grpc

import (
	"context"
	"log"

	"zephyrvpn/technologist-service/internal/models"
	"zephyrvpn/technologist-service/internal/services"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// RecipeServer реализует gRPC сервер для RecipeService
type RecipeServer struct {
	recipeService *services.RecipeService
	// TODO: добавить pb.UnimplementedRecipeServiceServer когда будет proto
}

// NewRecipeServer создает новый gRPC сервер для рецептов
func NewRecipeServer(recipeService *services.RecipeService) *RecipeServer {
	return &RecipeServer{
		recipeService: recipeService,
	}
}

// GetRecipe получает рецепт по ID (заглушка, будет реализовано после генерации proto)
func (s *RecipeServer) GetRecipe(ctx context.Context, req interface{}) (interface{}, error) {
	// TODO: реализовать после генерации proto файлов
	log.Println("⚠️ GetRecipe gRPC method called (not implemented yet)")
	return nil, status.Errorf(codes.Unimplemented, "method GetRecipe not implemented")
}

// CreateRecipe создает новый рецепт (заглушка)
func (s *RecipeServer) CreateRecipe(ctx context.Context, req interface{}) (interface{}, error) {
	// TODO: реализовать после генерации proto файлов
	log.Println("⚠️ CreateRecipe gRPC method called (not implemented yet)")
	return nil, status.Errorf(codes.Unimplemented, "method CreateRecipe not implemented")
}

// UpdateRecipe обновляет рецепт (заглушка)
func (s *RecipeServer) UpdateRecipe(ctx context.Context, req interface{}) (interface{}, error) {
	// TODO: реализовать после генерации proto файлов
	log.Println("⚠️ UpdateRecipe gRPC method called (not implemented yet)")
	return nil, status.Errorf(codes.Unimplemented, "method UpdateRecipe not implemented")
}

// DeleteRecipe удаляет рецепт (заглушка)
func (s *RecipeServer) DeleteRecipe(ctx context.Context, req interface{}) (interface{}, error) {
	// TODO: реализовать после генерации proto файлов
	log.Println("⚠️ DeleteRecipe gRPC method called (not implemented yet)")
	return nil, status.Errorf(codes.Unimplemented, "method DeleteRecipe not implemented")
}

// Helper function для конвертации models.Recipe в proto message
func convertRecipeToProto(recipe *models.Recipe) interface{} {
	// TODO: реализовать после генерации proto файлов
	return nil
}

// Helper function для конвертации proto message в models.Recipe
func convertProtoToRecipe(req interface{}) *models.Recipe {
	// TODO: реализовать после генерации proto файлов
	return nil
}

