package docker

import (
	"context"
	_ "github.com/lib/pq"
	"github.com/testcontainers/testcontainers-go"
	"log"
	"strconv"
	"sync"
)

func Tableworker(ctx context.Context, wg *sync.WaitGroup, postgresHost string, postgresPort int, postgresUser string, postgresPw string, postgresDb string, kafkaBootstrap string, deviceRepoUrl string) (err error) {
	log.Println("start tableworker")
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:           "ghcr.io/senergy-platform/timescale-tableworker:dev",
			AlwaysPullImage: true,
			Env: map[string]string{
				"POSTGRES_PW":           postgresPw,
				"POSTGRES_HOST":         postgresHost,
				"POSTGRES_DB":           postgresDb,
				"POSTGRES_USER":         postgresUser,
				"POSTGRES_PORT":         strconv.Itoa(postgresPort),
				"KAFKA_BOOTSTRAP":       kafkaBootstrap,
				"DEVICE_REPOSITORY_URL": deviceRepoUrl,
				// the old name serves tableworker images before the rename and can go once the test image reads only the new one
				"DEVICE_MANAGER_URL":          deviceRepoUrl,
				"USE_DISTRIBUTED_HYPERTABLES": "false",
				"DEBUG":                       "true",
			},
		},
		Started: true,
	})
	if err != nil {
		return err
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-ctx.Done()
		log.Println("DEBUG: remove container tableworker", c.Terminate(context.Background()))
	}()

	return err
}
