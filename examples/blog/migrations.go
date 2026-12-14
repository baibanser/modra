package main

import "github.com/modra-framework/modra/database/migration"

func blogMigrationSource() migration.Source {
	return migration.Source{
		Module: "blog",
		Migrations: []migration.Migration{
			{
				Name: "202601010101_create_posts",
				Up: `create table posts (
					id bigserial primary key,
					title text not null,
					body text not null,
					published boolean not null default false,
					created_at timestamptz not null default now()
				)`,
				Down: `drop table posts`,
			},
		},
	}
}
