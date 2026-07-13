package graphqlapi

import (
	"errors"

	"github.com/graphql-go/graphql"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/app"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/observability"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/ports"
)

// Resolver holds the dependencies the GraphQL resolvers need.
type Resolver struct {
	svc     *app.Service
	metrics *observability.Metrics
}

// NewSchema builds the MarketFlow GraphQL schema (8 root operations > 5).
func NewSchema(svc *app.Service, metrics *observability.Metrics) (graphql.Schema, error) {
	r := &Resolver{svc: svc, metrics: metrics}

	instructionType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Instruction",
		Fields: graphql.Fields{
			"id":             &graphql.Field{Type: graphql.NewNonNull(graphql.String)},
			"account":        &graphql.Field{Type: graphql.String},
			"symbol":         &graphql.Field{Type: graphql.String},
			"settlementDate": &graphql.Field{Type: graphql.String},
			"status":         &graphql.Field{Type: graphql.String},
			"netQty":         &graphql.Field{Type: graphql.String},
			"netCash":        &graphql.Field{Type: graphql.String},
			"attempts":       &graphql.Field{Type: graphql.Int},
			"failureReason":  &graphql.Field{Type: graphql.String},
			"version":        &graphql.Field{Type: graphql.Int},
			"createdAt":      &graphql.Field{Type: graphql.DateTime},
			"updatedAt":      &graphql.Field{Type: graphql.DateTime},
		},
	})

	obligationType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Obligation",
		Fields: graphql.Fields{
			"account":        &graphql.Field{Type: graphql.String},
			"symbol":         &graphql.Field{Type: graphql.String},
			"settlementDate": &graphql.Field{Type: graphql.String},
			"netQty":         &graphql.Field{Type: graphql.String},
			"netCash":        &graphql.Field{Type: graphql.String},
		},
	})

	instructionResultType := graphql.NewObject(graphql.ObjectConfig{
		Name: "InstructionResult",
		Fields: graphql.Fields{
			"instructionId": &graphql.Field{Type: graphql.String},
			"account":       &graphql.Field{Type: graphql.String},
			"symbol":        &graphql.Field{Type: graphql.String},
			"status":        &graphql.Field{Type: graphql.String},
			"failureReason": &graphql.Field{Type: graphql.String},
			"attempts":      &graphql.Field{Type: graphql.Int},
		},
	})

	batchType := graphql.NewObject(graphql.ObjectConfig{
		Name: "SettlementBatch",
		Fields: graphql.Fields{
			"settlementDate": &graphql.Field{Type: graphql.String},
			"obligations":    &graphql.Field{Type: graphql.Int},
			"instructions":   &graphql.Field{Type: graphql.Int},
			"settled":        &graphql.Field{Type: graphql.Int},
			"failed":         &graphql.Field{Type: graphql.Int},
			"results":        &graphql.Field{Type: graphql.NewList(instructionResultType)},
		},
	})

	breakType := graphql.NewObject(graphql.ObjectConfig{
		Name: "BreakPrediction",
		Fields: graphql.Fields{
			"instructionId": &graphql.Field{Type: graphql.String},
			"probability":   &graphql.Field{Type: graphql.Float},
			"reason":        &graphql.Field{Type: graphql.String},
		},
	})

	statsType := graphql.NewObject(graphql.ObjectConfig{
		Name: "SettlementStats",
		Fields: graphql.Fields{
			"trades":       &graphql.Field{Type: graphql.Int},
			"instructions": &graphql.Field{Type: graphql.Int},
			"pending":      &graphql.Field{Type: graphql.Int},
			"submitted":    &graphql.Field{Type: graphql.Int},
			"settled":      &graphql.Field{Type: graphql.Int},
			"failed":       &graphql.Field{Type: graphql.Int},
		},
	})

	ingestResultType := graphql.NewObject(graphql.ObjectConfig{
		Name: "IngestResult",
		Fields: graphql.Fields{
			"tradeId":    &graphql.Field{Type: graphql.String},
			"idempotent": &graphql.Field{Type: graphql.Boolean},
		},
	})

	healthType := graphql.NewObject(graphql.ObjectConfig{
		Name: "Health",
		Fields: graphql.Fields{
			"status":  &graphql.Field{Type: graphql.String},
			"breaker": &graphql.Field{Type: graphql.String},
		},
	})

	query := graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{
			"health": &graphql.Field{Type: healthType, Resolve: r.resolveHealth},
			"instruction": &graphql.Field{
				Type:    instructionType,
				Args:    graphql.FieldConfigArgument{"id": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)}},
				Resolve: r.resolveInstruction,
			},
			"instructions": &graphql.Field{
				Type:    graphql.NewList(instructionType),
				Args:    graphql.FieldConfigArgument{"limit": &graphql.ArgumentConfig{Type: graphql.Int, DefaultValue: 50}},
				Resolve: r.resolveInstructions,
			},
			"obligations": &graphql.Field{
				Type:    graphql.NewList(obligationType),
				Args:    graphql.FieldConfigArgument{"settlementDate": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)}},
				Resolve: r.resolveObligations,
			},
			"predictBreaks": &graphql.Field{
				Type:    graphql.NewList(breakType),
				Args:    graphql.FieldConfigArgument{"limit": &graphql.ArgumentConfig{Type: graphql.Int, DefaultValue: 20}},
				Resolve: r.resolvePredictBreaks,
			},
			"stats": &graphql.Field{Type: statsType, Resolve: r.resolveStats},
		},
	})

	mutation := graphql.NewObject(graphql.ObjectConfig{
		Name: "Mutation",
		Fields: graphql.Fields{
			"ingestTrade": &graphql.Field{
				Type: ingestResultType,
				Args: graphql.FieldConfigArgument{
					"account":        &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"symbol":         &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"side":           &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"quantity":       &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"price":          &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"settlementDate": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)},
					"idempotencyKey": &graphql.ArgumentConfig{Type: graphql.String, DefaultValue: ""},
				},
				Resolve: r.resolveIngestTrade,
			},
			"runSettlement": &graphql.Field{
				Type:    batchType,
				Args:    graphql.FieldConfigArgument{"settlementDate": &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String)}},
				Resolve: r.resolveRunSettlement,
			},
		},
	})

	return graphql.NewSchema(graphql.SchemaConfig{Query: query, Mutation: mutation})
}

func (r *Resolver) track(op string, fn func() (interface{}, error)) (interface{}, error) {
	res, err := fn()
	result := "ok"
	if err != nil {
		result = "error"
	}
	r.metrics.GraphQLRequests.WithLabelValues(op, result).Inc()
	return res, err
}

func (r *Resolver) resolveHealth(graphql.ResolveParams) (interface{}, error) {
	return r.track("health", func() (interface{}, error) {
		return map[string]interface{}{"status": "ok", "breaker": r.svc.BreakerState()}, nil
	})
}

func (r *Resolver) resolveInstruction(p graphql.ResolveParams) (interface{}, error) {
	return r.track("instruction", func() (interface{}, error) {
		id, _ := p.Args["id"].(string)
		view, err := r.svc.GetInstruction(p.Context, id)
		if errors.Is(err, ports.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return view, nil
	})
}

func (r *Resolver) resolveInstructions(p graphql.ResolveParams) (interface{}, error) {
	return r.track("instructions", func() (interface{}, error) {
		limit, _ := p.Args["limit"].(int)
		return r.svc.ListInstructions(p.Context, limit)
	})
}

func (r *Resolver) resolveObligations(p graphql.ResolveParams) (interface{}, error) {
	return r.track("obligations", func() (interface{}, error) {
		date, _ := p.Args["settlementDate"].(string)
		return r.svc.Obligations(p.Context, date)
	})
}

func (r *Resolver) resolvePredictBreaks(p graphql.ResolveParams) (interface{}, error) {
	return r.track("predictBreaks", func() (interface{}, error) {
		limit, _ := p.Args["limit"].(int)
		return r.svc.PredictBreaks(p.Context, limit)
	})
}

func (r *Resolver) resolveStats(p graphql.ResolveParams) (interface{}, error) {
	return r.track("stats", func() (interface{}, error) {
		return r.svc.Stats(p.Context)
	})
}

func (r *Resolver) resolveIngestTrade(p graphql.ResolveParams) (interface{}, error) {
	return r.track("ingestTrade", func() (interface{}, error) {
		return r.svc.IngestTrade(p.Context, app.IngestTradeCommand{
			Account:        argString(p, "account"),
			Symbol:         argString(p, "symbol"),
			Side:           argString(p, "side"),
			Quantity:       argString(p, "quantity"),
			Price:          argString(p, "price"),
			SettlementDate: argString(p, "settlementDate"),
			IdempotencyKey: argString(p, "idempotencyKey"),
		})
	})
}

func (r *Resolver) resolveRunSettlement(p graphql.ResolveParams) (interface{}, error) {
	return r.track("runSettlement", func() (interface{}, error) {
		return r.svc.RunSettlement(p.Context, app.RunSettlementCommand{SettlementDate: argString(p, "settlementDate")})
	})
}

func argString(p graphql.ResolveParams, name string) string {
	v, _ := p.Args[name].(string)
	return v
}
