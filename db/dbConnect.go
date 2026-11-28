package db

import (
	"context"
	"time"

	// "vault"

	"github.com/nahidhasan98/ajudge/errorhandling"
	"github.com/nahidhasan98/ajudge/vault"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// Connect function for connenting to DB
func Connect() (*mongo.Database, context.Context, context.CancelFunc) {
	dbName := vault.DatabaseName
	dbConnectionString := vault.DatabaseConnectionString

	dbClient, err := mongo.NewClient(options.Client().ApplyURI(dbConnectionString))
	errorhandling.Check(err)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = dbClient.Connect(ctx)
	errorhandling.Check(err)

	err = dbClient.Ping(ctx, readpref.Primary())
	errorhandling.Check(err)

	//return db
	return dbClient.Database(dbName), ctx, cancel
}

// EnsureCounter creates the single "counter" document (last used user/submission/contest IDs)
// if it doesn't exist yet, so a fresh/empty database works out of the box.
func EnsureCounter() {
	defer errorhandling.Recovery()

	DB, ctx, cancel := Connect()
	defer cancel()
	defer DB.Client().Disconnect(ctx)

	counter := DB.Collection("counter")
	n, err := counter.CountDocuments(ctx, bson.M{})
	errorhandling.Check(err)
	if err == nil && n == 0 {
		_, err = counter.InsertOne(ctx, bson.M{"lastUserID": 0, "lastSubmissionID": 0, "lastContestID": 0})
		errorhandling.Check(err)
	}
}
