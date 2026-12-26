# 部署单机版

请使用本分支的源码构建，并为单机版准备独立的数据目录。上游镜像不包含此分支的修改。

## 本机运行

安装 Go、Node.js、npm 和 Make 后，在项目根目录执行以下命令。

```sh
make release
BH_SERVER_HOST=127.0.0.1 BH_SERVER_PORT=8052 ./bin/baihu server
```

## Docker Compose

```sh
docker compose up -d --build
docker compose logs baihu
```

## 访问面板

在本机打开 http://127.0.0.1:8052 ，首次登录使用管理员账号 `admin` 和启动日志中生成的随机密码。登录后及时修改密码。

默认使用 SQLite，也支持 MySQL 和 PostgreSQL。请参考[配置说明](configuration.md)。启用加密变量前请配置并保存 `BAIHU_SECRET_KEY`。请勿使用旧版多节点数据库。
