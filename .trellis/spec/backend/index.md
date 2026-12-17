# Backend 规范索引

| 文档                                   | 说明                                                                           |
| :------------------------------------- | :----------------------------------------------------------------------------- |
| [conventions.md](./conventions.md)     | 垂直业务切片、显式装配、`chi`+`httpx`、`koanf/v2` 配置与后台生命周期           |
| [database.md](./database.md)           | PostgreSQL、`goose`、`sqlc`+`pgx/v5`、防 N+1、JOIN vs 两次查询、索引与分页规范 |
| [auth-security.md](./auth-security.md) | Access JWT + Refresh Cookie 轮换、CSRF 防护、`argon2id` 与角色守卫             |
