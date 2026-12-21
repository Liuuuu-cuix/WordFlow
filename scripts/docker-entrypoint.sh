#!/bin/sh
# 等待 MySQL 就绪后导入词库，再启动服务。
set -e

echo "waiting for mysql and importing word bank..."
until /app/wordbank import -file data/words.csv; do
  echo "mysql not ready yet, retrying in 3s..."
  sleep 3
done

echo "starting server..."
exec /app/server
