# Установка RKNetes

[English version](INSTALL.md) · [Что такое RKNetes](README.ru.md)

RKNetes — дистрибутив Kubernetes, поэтому установить его значит получить новый кластер, машины которого загружаются с его образа. Ведомства, которые всё ограничивают, работают внутри этого кластера и действуют только в неймспейсах, которые вы для них пометили. Кластер, из которого вы его устанавливаете, остаётся прежним.

## Что вы получите

| Приложение | Что оно даёт | Cozystack | Любой Kubernetes | Свой компьютер |
|---|---|---|---|---|
| RKNetes | Кластер на виртуальных машинах, которые загружаются с образа дистрибутива, с Cilium и работающими ведомствами | да | да, с KubeVirt | в Linux с KVM, в kind |
| RKNetes Handbook | Документация в виде сайта | да | да | с Docker |
| RKNetes Lab | Пять упражнений, в которых код ведомств выполняется в браузере, без кластера; на английском языке | да | да | с Docker |
| RKNetes Workbench | Все три приложения одним заказом | да | нет, ему нужны Flux и каталог Cozystack; установите три приложения по отдельности | нет |

Образы собраны для процессоров x86-64. Образы справочника, упражнений и provisioner, программы, которая устанавливает машины, работают и на arm64.

## В Cozystack

### Что понадобится

- Cozystack 1.7.1 или новее: это первый релиз, в котором `cozypkg` проверяет подпись репозитория.
- Чтобы подключить каталог, нужны права администратора кластера Cozystack и программа `flux`, которую вызывает `cozypkg`. Как её установить, описано в [документации Flux](https://fluxcd.io/flux/installation/#install-the-flux-cli). Чтобы заказывать, нужен kubeconfig тенанта или роль `super-admin` в нём. Роли `admin` доступны только приложения из состава Cozystack.
- Для кластера в Cozystack должны работать виртуальные машины. Нода запрашивает 2 ГиБ памяти, если не изменить `memoryRequest`, и может занять 4 ГиБ. Том ей не нужен, если вы не выбрали класс хранения: тогда её диск, не больше 20 ГиБ, лежит на том хосте, где она работает.
- Нодам нужен доступ в интернет. Они скачивают образы с docker.io, quay.io, registry.k8s.io и ghcr.io, а дополнения, например CoreDNS, — с kuberoot-dev.github.io. Имена они узнают у DNS-серверов 1.1.1.1 и 8.8.8.8, если вы не указали другие в `nameservers`.

### Где взять cozypkg

Linux, amd64 (для arm64 замените `amd64` во всех именах):

```bash
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-linux-amd64.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
sha256sum --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-linux-amd64.tar.gz cozypkg
sudo install cozypkg /usr/local/bin/
```

macOS, Apple silicon (для Intel замените `arm64` на `amd64`):

```bash
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-darwin-arm64.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
shasum -a 256 --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-darwin-arm64.tar.gz cozypkg
sudo install cozypkg /usr/local/bin/
```

### Администратору: подключить репозиторий

```bash
cozypkg tap oci://ghcr.io/tym83/rknetes/catalog:v0.1.0
```

Эта команда регистрирует репозиторий и ничего не устанавливает. Чтобы его приложения появились в каталоге, создайте `Package`:

```bash
kubectl apply -f - <<'YAML'
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: rknetes.apps
spec:
  variant: default
YAML
```

Команда `cozypkg add rknetes.apps` создаёт такой же `Package`, но сначала спрашивает о варианте. Версия 1.8.1 может спросить и о пакетах самой платформы, которые этому каталогу не нужны, например `cozystack.keycloak`, и по нажатию Enter установит их. Если вы увидели такой вопрос, нажмите Ctrl-C: пока вы не ответили на последний, ничего не создаётся. Манифест вопросов не задаёт.

Приложения появились, если эта команда выводит четыре строки:

```bash
kubectl get applicationdefinitions | grep rknetes
```

После этого API-сервер Cozystack перезапускается, чтобы узнать о новых видах объектов. Это занимает до трёх минут, и до тех пор заказ может завершиться ошибкой `no matches for kind`. Дождитесь перезапуска:

```bash
until kubectl api-resources --api-group=apps.cozystack.io 2>/dev/null | grep rknetes; do sleep 5; done
kubectl -n cozy-system rollout status deployment/cozystack-api
```

### Тенанту: заказать кластер

Откройте в панели раздел каталога **Kubernetes Distributions**, выберите **RKNetes**, задайте имя и нажмите кнопку создания. У всех параметров есть значения по умолчанию, с ними получится кластер из одной ноды.

То же самое манифестом, для тенанта с именем `example`:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Rknetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  nodes: 1
```

Кластер готов, когда появился его kubeconfig:

```bash
kubectl -n tenant-example wait tenantsecret/rknetes-demo-admin-kubeconfig --for=create --timeout=20m
```

Секреты своих приложений тенант читает как `tenantsecret`, а `kubectl get secret` ему запрещён. Справочник и упражнения заказываются так же, как `RknetesHandbook` и `RknetesLab`, а все три приложения сразу — как `RknetesWorkbench`.

### Пользоваться кластером

Со своего компьютера, через кластер Cozystack:

```bash
kubectl -n tenant-example get tenantsecret rknetes-demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' \
  | base64 -d | sed 's#server: .*#server: https://127.0.0.1:6443#' >rknetes.conf
kubectl -n tenant-example port-forward deployment/rknetes-demo-provisioner 6443:6443
```

Чтобы перенаправить порт, здесь и ниже нужны права администратора платформы: в роли тенанта это право не входит. В другом терминале:

```bash
kubectl --kubeconfig rknetes.conf get nodes
kubectl --kubeconfig rknetes.conf -n rknet-system get стручки
```

Сначала начинает отвечать API. Cilium и ведомства запускаются в течение нескольких минут, пока скачиваются их образы. Когда всё готово, вторая команда показывает `maxlet`, `release`, `rknet-admission`, `rknet-controller`, `tspu` и `watch-office` в состоянии `Running`.

Поды того же тенанта могут использовать ключ `admin.svc` из этого секрета без изменений. Если кластеру нужен собственный адрес, закажите его с `external: true`. Тогда в ключе `admin.conf` окажется kubeconfig, который работает отовсюду, откуда доступен этот адрес.

Как ввести первое ограничение и что означают параметры, рассказывает страница [RKNetes в Cozystack](marketplace/repos/rknetes/packages/apps/rknetes/README.md) (на английском языке).

Справочник и упражнения получают адрес, когда задан параметр `host`. Без него упражнения открывает команда `kubectl -n tenant-example port-forward service/rknetes-lab-demo 8080:80`, они будут по адресу http://127.0.0.1:8080/lab/.

### Обновить и удалить

Чтобы обновить каталог, администратор выполняет `cozypkg tap` с новой версией. Работающие кластеры обновляются частично: provisioner заменяется сразу, а виртуальная машина до перезапуска работает с тем образом, с которого загрузилась.

Тенант удаляет заказ в панели или командой

```bash
kubectl -n tenant-example delete rkneteses.apps.cozystack.io demo
```

Вместе с заказом удаляются машины с дисками и kubeconfig. Администратор убирает приложения из каталога командами

```bash
cozypkg del rknetes.apps
cozypkg untap rknetes.apps
```

Сначала удалите заказы: после отключения каталога управлять ими будет нечем.

## В любом Kubernetes

### Кластер на KubeVirt

Нода RKNetes — это целая машина, поэтому в другом кластере Kubernetes ей нужен [KubeVirt](https://kubevirt.io), который запускает виртуальные машины как поды. На хостах должны быть `/dev/kvm` и процессоры x86-64, а вам понадобится Helm 3.8 или новее. Если KubeVirt ещё не установлен, его устанавливает администратор:

```bash
kubectl apply -f https://github.com/kubevirt/kubevirt/releases/download/v1.9.0/kubevirt-operator.yaml
kubectl apply -f https://github.com/kubevirt/kubevirt/releases/download/v1.9.0/kubevirt-cr.yaml
kubectl -n kubevirt wait kubevirt/kubevirt --for=condition=Available --timeout=15m
```

Дальше достаточно прав в одном неймспейсе:

```bash
helm install demo oci://ghcr.io/tym83/rknetes/charts/rknetes --version 0.1.0 \
  --namespace rknetes --create-namespace
kubectl -n rknetes wait secret/demo-admin-kubeconfig --for=create --timeout=20m
```

Доступ к API кластера:

```bash
kubectl -n rknetes get secret demo-admin-kubeconfig -o jsonpath='{.data.admin\.svc}' \
  | base64 -d | sed 's#server: .*#server: https://127.0.0.1:6443#' >rknetes.conf
kubectl -n rknetes port-forward deployment/demo-provisioner 6443:6443
```

В другом терминале:

```bash
kubectl --kubeconfig rknetes.conf get nodes
kubectl --kubeconfig rknetes.conf -n rknet-system get стручки
```

Параметры приложения — это значения чарта, например `--set nodes=3`. Для `storageClass` нужен ещё [Containerized Data Importer](https://github.com/kubevirt/containerized-data-importer) проекта KubeVirt; в Cozystack он уже есть.

Команда `helm uninstall demo --namespace rknetes` удаляет кластер вместе со всем содержимым.

### Справочник и упражнения

Им нужен только сам кластер:

```bash
helm install rknetes-handbook oci://ghcr.io/tym83/rknetes/charts/rknetes-handbook --version 0.1.0 --namespace rknetes --create-namespace --wait
helm install rknetes-lab oci://ghcr.io/tym83/rknetes/charts/rknetes-lab --version 0.1.0 --namespace rknetes --wait
kubectl -n rknetes port-forward service/rknetes-lab 8080:80
```

После этого упражнения открываются по адресу http://127.0.0.1:8080/lab/.

## На своём компьютере

### Упражнения и справочник

```bash
docker run --rm -p 127.0.0.1:8080:8080 ghcr.io/tym83/rknetes/site:v0.1.0
```

Откройте http://127.0.0.1:8080/. Остановить сайт можно нажатием Ctrl-C.

### Кластер

Понадобятся Linux на процессоре x86-64 с KVM, Docker, [kind](https://kind.sigs.k8s.io), kubectl и Helm, 8 ГиБ свободной памяти и 30 ГБ на диске. Проверьте, что KVM доступен, и создайте кластер, из которого пойдёт установка:

```bash
ls -l /dev/kvm
kind create cluster --name kind
docker exec kind-control-plane sysctl -w net.ipv4.conf.all.proxy_arp=1
```

Последняя команда разрешает ноде kind отвечать на ARP-запросы за поды. Без неё виртуальная машина запустится, но другие поды не смогут к ней обратиться. Дальше выполните раздел [Кластер на KubeVirt](#кластер-на-kubevirt) с первой команды. Команда `kind delete cluster --name kind` удаляет всё.

## Если что-то не работает

В командах ниже `rknetes-demo` и `tenant-example` — это имя вашего релиза и его неймспейс.

**Kubeconfig не появляется.** Чего ждёт provisioner, видно в его журнале: там есть строка о каждом изменении состояния машины.

```bash
kubectl -n tenant-example logs deployment/rknetes-demo-provisioner
```

- Если последняя строка — `not started`, посмотрите на машину и её под командами `kubectl -n tenant-example get vmi,pods` и `kubectl -n tenant-example get events --sort-by=.lastTimestamp`. Сообщение с `exceeded quota` означает, что квоты неймспейса не хватает для машины, а `Insufficient devices.kubevirt.io/kvm` — что ни на одном хосте нет `/dev/kvm`.
- Если последняя строка — `no answer`, подождите: на загруженном хосте первая загрузка занимает несколько минут. Если ответа нет и через десять минут, хотя команда `kubectl -n tenant-example logs -l kubevirt.io=virt-launcher -c guest-console-log --tail=-1 | grep eth0` показывает адрес ноды, значит, сеть не пропускает трафик от подов к машине. [В kind](#кластер) это исправляет одна настройка.

**Ноды остаются в состоянии `NotReady` или нет неймспейса `rknet-system`.** Ноды не могут скачать образы. Посмотрите на события командой `kubectl --kubeconfig rknetes.conf get events --all-namespaces --sort-by=.lastTimestamp`. Если имена реестров не находятся, укажите в `nameservers` DNS-серверы, доступные машинам.

**`kubectl port-forward service/rknetes-demo` отвечает `invalid service ... Service is defined without a selector`.** Перенаправляйте порт на `deployment/rknetes-demo-provisioner`, как показано выше: он передаёт соединения нодам.

**`kubectl port-forward` отвечает `unable to listen on any of the requested ports`.** Порт 6443 на вашем компьютере уже занят. Укажите другой в обоих местах, например `26443:6443` и `https://127.0.0.1:26443`.

**Ограничение не действует.** Ведомства действуют только в неймспейсах с меткой `rknetes.su/lab=true`. Для ThrottlePolicy нужно ещё, чтобы два пода работали на разных нодах.

**`kubectl exec` отклонён с сообщением `Звонки ограничены`.** В этом неймспейсе есть CallRestriction, и он работает как задумано. Удалите его или воспользуйтесь [шлюзом MAX](docs/design.ru.md).

**После перезапуска кластер пуст.** Единственная нода без `storageClass` получает новый диск при каждом новом запуске своей виртуальной машины. Как этого избежать, описано в разделе [What happens to the data](marketplace/repos/rknetes/packages/apps/rknetes/README.md#what-happens-to-the-data) (на английском языке).

Если ничего не помогло, [создайте issue](https://github.com/tym83/rknetes/issues) и приложите журнал provisioner.
