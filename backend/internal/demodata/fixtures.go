package demodata

import "github.com/google/uuid"

type Company struct {
	StubID     uint
	SyntheticU string
	Name       string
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
		{StubID: 1, SyntheticU: "U_67", Name: "ИП Компания 1"},
		{StubID: 2, SyntheticU: "U_76", Name: "ООО Компания 2"},
		{StubID: 3, SyntheticU: "U_80", Name: "АО Компания 3"},
		{StubID: 4, SyntheticU: "U_81", Name: "ИП Компания 4"},
		{StubID: 5, SyntheticU: "U_84", Name: "ООО Компания 5"},
		{StubID: 6, SyntheticU: "U_87", Name: "АО Компания 6"},
		{StubID: 7, SyntheticU: "U_91", Name: "ИП Компания 7"},
		{StubID: 8, SyntheticU: "U_92", Name: "ООО Компания 8"},
		{StubID: 9, SyntheticU: "U_93", Name: "АО Компания 9"},
	}
	return []User{
		{StubID: 1, ID: uuid.MustParse("33333333-3333-3333-3333-333333333333"), Email: "user1@test.com", Password: "pass1", Companies: []Company{companies[0], companies[1]}},
		{StubID: 2, ID: uuid.MustParse("22222222-2222-2222-2222-222222222222"), Email: "user2@test.com", Password: "pass2", Companies: []Company{companies[2]}},
		{StubID: 3, ID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), Email: "user3@test.com", Password: "pass3", Companies: []Company{companies[3], companies[4]}},
		{StubID: 4, ID: uuid.MustParse("44444444-4444-4444-4444-444444444444"), Email: "user4@test.com", Password: "pass4", Companies: []Company{companies[5], companies[6], companies[7]}},
		{StubID: 5, ID: uuid.MustParse("55555555-5555-5555-5555-555555555555"), Email: "user5@test.com", Password: "pass5", Companies: []Company{companies[8]}},
	}
}
