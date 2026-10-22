package auth

// Роли, известные системе.
//
// Роли определяются в Keycloak realm (см. keycloak/realm-export.json) и
// дублируются в локальную таблицу user_roles при каждом запросе через middleware
// Authenticate. Источник правды — Keycloak; user_roles в Postgres — кэш для SQL-запросов
// (например, "выдать всех юристов", "пользователи с ролью admin").
//
// Добавлять новые роли сюда И в realm-export.json одновременно.
const (
	RoleAdmin         = "admin"
	RoleServiceLawyer = "service_lawyer"
	RoleUser          = "user"
)

// AllRoles возвращает множество известных ролей.
// Используется в middleware для sanity-check и в репозитории для очистки устаревших.
func AllRoles() []string {
	return []string{RoleAdmin, RoleServiceLawyer, RoleUser}
}

// IsValidRole проверяет, что строка — одна из известных ролей.
// Используется при синхронизации ролей из JWT: неизвестные роли из Keycloak
// (например, offline_access, default-roles-...) молча игнорируются.
func IsValidRole(role string) bool {
	switch role {
	case RoleAdmin, RoleServiceLawyer, RoleUser:
		return true
	}
	return false
}

// HasRole отвечает, есть ли у пользователя роль.
func HasRole(user User, role string) bool {
	for _, r := range user.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// IsAdminOrLawyer — shortcut для middleware: пускать только админов и юристов.
// Используется на endpoint-ах модерации ленты.
func IsAdminOrLawyer(user User) bool {
	return HasRole(user, RoleAdmin) || HasRole(user, RoleServiceLawyer)
}
