package grpc

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"zephyrvpn/organization-service/internal/models"
	pb "zephyrvpn/organization-service/internal/pb"
	"zephyrvpn/organization-service/internal/services"
)

// OrganizationGRPCServer реализует gRPC сервер для OrganizationService
type OrganizationGRPCServer struct {
	pb.UnimplementedOrganizationServiceServer
	legalEntityService *services.LegalEntityService
	branchService      *services.BranchService
}

// NewOrganizationGRPCServer создает новый gRPC сервер
func NewOrganizationGRPCServer(
	legalEntityService *services.LegalEntityService,
	branchService *services.BranchService,
) *OrganizationGRPCServer {
	return &OrganizationGRPCServer{
		legalEntityService: legalEntityService,
		branchService:      branchService,
	}
}

// GetBranch получает филиал по ID
func (s *OrganizationGRPCServer) GetBranch(ctx context.Context, req *pb.GetBranchRequest) (*pb.BranchResponse, error) {
	log.Printf("📦 GetBranch gRPC: получен запрос для филиала %s", req.BranchId)

	branch, err := s.branchService.GetBranchByID(ctx, req.BranchId)
	if err != nil {
		return nil, fmt.Errorf("филиал не найден: %w", err)
	}

	return &pb.BranchResponse{
		Branch: convertBranchToProto(branch),
	}, nil
}

// GetBranches получает список филиалов
func (s *OrganizationGRPCServer) GetBranches(ctx context.Context, req *pb.GetBranchesRequest) (*pb.BranchesResponse, error) {
	log.Printf("📦 GetBranches gRPC: получен запрос (legal_entity_id: %v)", req.LegalEntityId)

	var legalEntityID *string
	if req.LegalEntityId != nil && *req.LegalEntityId != "" {
		legalEntityID = req.LegalEntityId
	}

	branches, err := s.branchService.GetAllBranches(ctx, legalEntityID)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения филиалов: %w", err)
	}

	protoBranches := make([]*pb.Branch, len(branches))
	for i, branch := range branches {
		protoBranches[i] = convertBranchToProto(&branch)
	}

	return &pb.BranchesResponse{
		Branches: protoBranches,
		Count:    int32(len(protoBranches)),
	}, nil
}

// GetLegalEntity получает ИП по ID
func (s *OrganizationGRPCServer) GetLegalEntity(ctx context.Context, req *pb.GetLegalEntityRequest) (*pb.LegalEntityResponse, error) {
	log.Printf("📦 GetLegalEntity gRPC: получен запрос для ИП %s", req.LegalEntityId)

	legalEntity, err := s.legalEntityService.GetLegalEntityByID(ctx, req.LegalEntityId)
	if err != nil {
		return nil, fmt.Errorf("ИП не найдено: %w", err)
	}

	return &pb.LegalEntityResponse{
		LegalEntity: convertLegalEntityToProto(legalEntity),
	}, nil
}

// GetAllLegalEntities получает список всех ИП (с опциональным включением филиалов)
func (s *OrganizationGRPCServer) GetAllLegalEntities(ctx context.Context, req *pb.GetAllLegalEntitiesRequest) (*pb.GetAllLegalEntitiesResponse, error) {
	log.Printf("📦 GetAllLegalEntities gRPC: получен запрос (with_branches: %v)", req.WithBranches)

	if req.WithBranches {
		// Возвращаем ИП с филиалами
		entities, err := s.legalEntityService.GetAllLegalEntitiesWithBranches(ctx)
		if err != nil {
			return nil, fmt.Errorf("ошибка получения ИП с филиалами: %w", err)
		}

		log.Printf("📦 GetAllLegalEntities: найдено %d ИП с филиалами", len(entities))

		protoEntities := make([]*pb.LegalEntityWithBranches, len(entities))
		for i, entity := range entities {
			protoBranches := make([]*pb.Branch, len(entity.Branches))
			for j, branch := range entity.Branches {
				protoBranches[j] = convertBranchToProto(&branch)
			}

			log.Printf("  📍 ИП %s (%s): %d филиалов", entity.LegalEntity.Name, entity.LegalEntity.ID, len(entity.Branches))

			protoEntities[i] = &pb.LegalEntityWithBranches{
				LegalEntity: convertLegalEntityToProto(&entity.LegalEntity),
				Branches:    protoBranches,
			}
		}

		return &pb.GetAllLegalEntitiesResponse{
			LegalEntities: protoEntities,
			Count:         int32(len(protoEntities)),
		}, nil
	} else {
		// Возвращаем только ИП без филиалов
		entities, err := s.legalEntityService.GetAllLegalEntities(ctx)
		if err != nil {
			return nil, fmt.Errorf("ошибка получения ИП: %w", err)
		}

		protoEntities := make([]*pb.LegalEntity, len(entities))
		for i, entity := range entities {
			protoEntities[i] = convertLegalEntityToProto(&entity)
		}

		return &pb.GetAllLegalEntitiesResponse{
			LegalEntitiesSimple: protoEntities,
			Count:                int32(len(protoEntities)),
		}, nil
	}
}

// convertBranchToProto конвертирует модель Branch в protobuf Branch
func convertBranchToProto(branch *models.Branch) *pb.Branch {
	pbBranch := &pb.Branch{
		Id:                  branch.ID,
		Name:                branch.Name,
		Address:             branch.Address,
		City:                branch.City,
		Phone:               branch.Phone,
		Email:               branch.Email,
		LegalEntityId:       "",
		IsActive:            branch.IsActive,
		CreatedAt:           branch.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:           branch.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		BranchType:          branch.BranchType,
		IsTemporaryClosed:   branch.IsTemporaryClosed,
		TemporaryClosedReason: branch.TemporaryClosedReason,
	}

	if branch.LegalEntityID != nil {
		pbBranch.LegalEntityId = *branch.LegalEntityID
	}

	if branch.Latitude != nil {
		pbBranch.Latitude = branch.Latitude
	}

	if branch.Longitude != nil {
		pbBranch.Longitude = branch.Longitude
	}

	// Парсим accepted_payments из JSON
	if len(branch.AcceptedPayments) > 0 {
		var acceptedPayments []string
		if err := json.Unmarshal(branch.AcceptedPayments, &acceptedPayments); err == nil {
			pbBranch.AcceptedPayments = acceptedPayments
		}
	}

	return pbBranch
}

// convertLegalEntityToProto конвертирует модель LegalEntity в protobuf LegalEntity
func convertLegalEntityToProto(legalEntity *models.LegalEntity) *pb.LegalEntity {
	return &pb.LegalEntity{
		Id:             legalEntity.ID,
		Name:           legalEntity.Name,
		Inn:            legalEntity.INN,
		Type:           legalEntity.Type,
		IsActive:       legalEntity.IsActive,
		CreatedAt:      legalEntity.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:      legalEntity.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		BankAccount:    legalEntity.BankAccount,
		Bic:            legalEntity.BIC,
		TaxSystem:      legalEntity.TaxSystem,
		CashRegisterId: legalEntity.CashRegisterID,
	}
}

