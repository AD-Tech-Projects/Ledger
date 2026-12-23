package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrDuplicatedKey is returned by Create when a unique constraint is violated, so services can detect duplicates
// without depending on the database driver
var ErrDuplicatedKey = errors.New("duplicated key")

// uniqueViolationCode is the PostgreSQL error code of unique_violation
const uniqueViolationCode = "23505"

type GormRepository[M any, E any] struct {
	db         *gorm.DB
	toDomain   func(*M) *E
	fromDomain func(*E) *M
}

type QueryOption[M any] func(*gorm.DB) *gorm.DB

func NewRepository[M any, E any](
	db *gorm.DB,
	toDomain func(*M) *E,
	fromDomain func(*E) *M,
) *GormRepository[M, E] {
	return &GormRepository[M, E]{
		db:         db,
		toDomain:   toDomain,
		fromDomain: fromDomain,
	}
}

func (r *GormRepository[M, E]) WithDB(db *gorm.DB) *GormRepository[M, E] {
	return &GormRepository[M, E]{
		db:         db,
		toDomain:   r.toDomain,
		fromDomain: r.fromDomain,
	}
}

func (r *GormRepository[M, E]) Create(ctx context.Context, domainEntity *E) error {
	model := r.fromDomain(domainEntity)
	if err := r.db.WithContext(ctx).Create(model).Error; err != nil {
		var pgError *pgconn.PgError
		isUniqueViolation := errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &pgError) && pgError.Code == uniqueViolationCode)
		if isUniqueViolation {
			return fmt.Errorf("%w: %w", ErrDuplicatedKey, err)
		}
		return err
	}

	return nil
}

// CreateIfAbsent inserts the entity unless it conflicts with an existing row of a unique constraint (ON CONFLICT DO NOTHING),
// returning whether it was inserted.
// NOTE - unlike a failed insert, a conflict does not abort the PostgreSQL transaction the repository is bound to
func (r *GormRepository[M, E]) CreateIfAbsent(ctx context.Context, domainEntity *E) (bool, error) {
	model := r.fromDomain(domainEntity)
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(model)
	if result.Error != nil {
		return false, result.Error
	}

	return result.RowsAffected > 0, nil
}

func (r *GormRepository[M, E]) GetByID(
	ctx context.Context,
	id string,
	options ...QueryOption[M],
) (*E, error) {
	query := r.db.WithContext(ctx)
	for _, option := range options {
		query = option(query)
	}

	var model M
	err := query.Where(clause.Eq{
		Column: clause.Column{
			Table: clause.CurrentTable,
			Name:  "id",
		},
		Value: id,
	}).First(&model).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return r.toDomain(&model), nil
}

func (r *GormRepository[M, E]) FindOne(
	ctx context.Context,
	filter *E,
	options ...QueryOption[M],
) (*E, error) {
	query := r.db.WithContext(ctx)
	for _, option := range options {
		query = option(query)
	}
	if filter != nil {
		query = query.Where(r.fromDomain(filter))
	}

	var model M
	err := query.First(&model).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return r.toDomain(&model), nil
}

func (r *GormRepository[M, E]) FindAll(
	ctx context.Context,
	filter *E,
	options ...QueryOption[M],
) ([]*E, error) {
	query := r.db.WithContext(ctx)
	for _, option := range options {
		query = option(query)
	}
	if filter != nil {
		query = query.Where(r.fromDomain(filter))
	}

	var models []M
	if err := query.Find(&models).Error; err != nil {
		return nil, err
	}

	entities := make([]*E, 0, len(models))
	for index := range models {
		entities = append(entities, r.toDomain(&models[index]))
	}

	return entities, nil
}

func (r *GormRepository[M, E]) Update(ctx context.Context, domainEntity *E) error {
	model := r.fromDomain(domainEntity)
	// NOTE - domain entities do not carry the creation timestamp, so it must never be overwritten on updates
	err := r.db.WithContext(ctx).Omit("created_at").Save(model).Error
	if err != nil {
		var pgError *pgconn.PgError
		isUniqueViolation := errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &pgError) && pgError.Code == uniqueViolationCode)
		if isUniqueViolation {
			return fmt.Errorf("%w: %w", ErrDuplicatedKey, err)
		}
	}
	return err
}

func (r *GormRepository[M, E]) Delete(ctx context.Context, id string) error {
	var model M
	return r.db.WithContext(ctx).Delete(&model, id).Error
}

func (r *GormRepository[M, E]) Transaction(
	ctx context.Context,
	fn func(*gorm.DB) error,
) error {
	return r.db.WithContext(ctx).Transaction(fn)
}

// Locks the selected rows (SELECT ... FOR UPDATE) until the end of the database transaction
func ForUpdate[M any]() QueryOption[M] {
	return func(db *gorm.DB) *gorm.DB {
		return db.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate})
	}
}

// Joins the association (loading it and allowing filtering and sorting by its fields); the zero value of
// Association is not declared by MustAssociation, so it is rejected as a query error instead of joining nothing
func Join[M any, T any](association Association[M, T]) QueryOption[M] {
	return func(db *gorm.DB) *gorm.DB {
		if association.path == "" {
			db.AddError(errors.New("repositories: undeclared association, use MustAssociation"))
			return db
		}
		return db.Joins(association.path)
	}
}
