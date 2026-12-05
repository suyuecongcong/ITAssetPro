package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

type ActorContext struct {
	UserID                int64
	SessionID             int64
	EffectiveRoles        []string
	DepartmentScopes      []int64
	LocationScopes        []model.LocationAccessScope
	GlobalDepartmentScope bool
	GlobalLocationScope   bool
	ScopedITEngineer      bool
	RequestID             string
	AuthenticatedAt       time.Time
	ClientIP              string
	UserAgent             string
}

type ActorResolver interface {
	Resolve(ctx context.Context, userID, sessionID int64, requestID, clientIP, userAgent string) (ActorContext, error)
}

type databaseActorResolver struct{ db *gorm.DB }

func NewDatabaseActorResolver(db *gorm.DB) ActorResolver { return &databaseActorResolver{db: db} }

func (r *databaseActorResolver) Resolve(ctx context.Context, userID, sessionID int64, requestID, clientIP, userAgent string) (ActorContext, error) {
	if r == nil || r.db == nil || userID <= 0 {
		return ActorContext{}, NewUnauthenticatedAIError(errors.New("invalid actor identity"))
	}
	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return ActorContext{}, NewDependencyBadGatewayAIError(fmt.Errorf("begin actor snapshot: %w", tx.Error))
	}
	defer tx.Rollback()
	var user model.User
	if err := tx.First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ActorContext{}, NewUnauthenticatedAIError(errors.New("user not found"))
		}
		return ActorContext{}, NewDependencyBadGatewayAIError(fmt.Errorf("load actor: %w", err))
	}
	if !user.IsActive() {
		return ActorContext{}, NewUnauthenticatedAIError(errors.New("user inactive"))
	}

	resolution, err := model.ResolveAIActorState(ctx, tx, &user)
	if err != nil {
		return ActorContext{}, NewDependencyBadGatewayAIError(fmt.Errorf("resolve actor state: %w", err))
	}
	actor := ActorContext{
		UserID:           user.ID,
		SessionID:        sessionID,
		EffectiveRoles:   resolution.Roles,
		RequestID:        requestID,
		AuthenticatedAt:  time.Now().UTC(),
		ClientIP:         clientIP,
		UserAgent:        userAgent,
		DepartmentScopes: resolution.DepartmentScopes,
		LocationScopes:   resolution.LocationScopes,
		ScopedITEngineer: resolution.ScopedITEngineer,
	}
	if actorHasRole(resolution.Roles, model.RoleAdmin) {
		actor.GlobalDepartmentScope = true
		actor.GlobalLocationScope = true
		return actor, nil
	}

	return actor, nil
}

func actorHasRole(roles []string, target string) bool {
	for _, role := range roles {
		if role == target {
			return true
		}
	}
	return false
}
