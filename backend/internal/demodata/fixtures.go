package demodata

import "github.com/google/uuid"

type Company struct {
	StubID uint
	ID     uuid.UUID
	Name   string
}

type User struct {
	StubID    uint
	ID        uuid.UUID
	Email     string
	Password  string
	Companies []Company
}

func Users() []User {
	companies := []Company{
		{StubID: 1, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000001"), Name: "ООО Ромашка"},
		{StubID: 2, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000002"), Name: "ИП Иванов"},
		{StubID: 3, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000003"), Name: "АО Технологии"},
		{StubID: 4, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000004"), Name: "ООО Север"},
		{StubID: 5, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000005"), Name: "ООО Вектор"},
		{StubID: 6, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000006"), Name: "ИП Петров"},
		{StubID: 7, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000007"), Name: "ООО Орбита"},
		{StubID: 8, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000008"), Name: "АО Прогресс"},
		{StubID: 9, ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000009"), Name: "ООО Маяк"},
	}
	return []User{
		{StubID: 1, ID: uuid.MustParse("33333333-3333-3333-3333-333333333333"), Email: "user1@test.com", Password: "pass1", Companies: []Company{companies[0], companies[1]}},
		{StubID: 2, ID: uuid.MustParse("22222222-2222-2222-2222-222222222222"), Email: "user2@test.com", Password: "pass2", Companies: []Company{companies[2]}},
		{StubID: 3, ID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Email: "user3@test.com", Password: "pass3", Companies: []Company{companies[3], companies[4]}},
		{StubID: 4, ID: uuid.MustParse("44444444-4444-4444-4444-444444444444"), Email: "user4@test.com", Password: "pass4", Companies: []Company{companies[5], companies[6], companies[7]}},
		{StubID: 5, ID: uuid.MustParse("55555555-5555-5555-5555-555555555555"), Email: "user5@test.com", Password: "pass5", Companies: []Company{companies[8]}},
	}
}
