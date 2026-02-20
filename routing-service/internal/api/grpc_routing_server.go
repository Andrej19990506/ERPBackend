package api

import (
	"context"
	"log"

	"zephyrvpn/routing-service/internal/pb"
	"zephyrvpn/routing-service/internal/services"
)

// RoutingGRPCServer реализует gRPC сервер для маршрутизации
type RoutingGRPCServer struct {
	pb.UnimplementedRoutingServiceServer
	routingService *services.RoutingService
}

// NewRoutingGRPCServer создает новый gRPC сервер для маршрутизации
func NewRoutingGRPCServer(routingService *services.RoutingService) *RoutingGRPCServer {
	return &RoutingGRPCServer{
		routingService: routingService,
	}
}

// FindNearestBranch находит ближайший филиал к указанным координатам
func (s *RoutingGRPCServer) FindNearestBranch(ctx context.Context, req *pb.FindBranchRequest) (*pb.BranchResponse, error) {
	log.Printf("📍 gRPC FindNearestBranch: lat=%.6f, lon=%.6f, isPickup=%v", req.Latitude, req.Longitude, req.IsPickup)

	// Находим ближайший филиал
	branch, distance, err := s.routingService.FindNearestBranch(ctx, req.Latitude, req.Longitude, req.IsPickup)
	if err != nil {
		log.Printf("❌ FindNearestBranch error: %v", err)
		return nil, err
	}

	// Конвертируем в protobuf формат
	pbBranch := &pb.Branch{
		Id:            branch.ID,
		Name:          branch.Name,
		Address:       branch.Address,
		City:          branch.City,
		Phone:         branch.Phone,
		Email:         branch.Email,
		Latitude:      0,
		Longitude:     0,
		LegalEntityId: "",
		IsActive:      branch.IsActive,
		BranchType:    branch.BranchType,
	}

	if branch.Latitude != nil {
		pbBranch.Latitude = *branch.Latitude
	}
	if branch.Longitude != nil {
		pbBranch.Longitude = *branch.Longitude
	}
	if branch.LegalEntityID != nil {
		pbBranch.LegalEntityId = *branch.LegalEntityID
	}

	return &pb.BranchResponse{
		Branch:   pbBranch,
		Distance: distance,
	}, nil
}

