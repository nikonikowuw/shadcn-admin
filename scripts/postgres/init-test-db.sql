-- Create isolated database for real PostgreSQL integration tests.
SELECT 'CREATE DATABASE tianshu_test'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'tianshu_test')\gexec
