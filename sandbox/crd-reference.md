# Agent Sandbox CRD 资源参考文档

本项目定义了 4 个自定义资源 (CRD)，分为两层：

- **核心层** (`agents.x-k8s.io`)：Sandbox
- **扩展层** (`extensions.agents.x-k8s.io`)：SandboxClaim、SandboxTemplate、SandboxWarmPool

## 资源关系总览

```
SandboxWarmPool ──引用──> SandboxTemplate
SandboxClaim ──引用───> SandboxTemplate ──生成──> Sandbox ──创建──> Pod / Service
```

- **SandboxTemplate**：定义 Pod 模板和网络策略，是可复用的配置模板
- **SandboxClaim**：声明式地请求一个 Sandbox，引用模板并管理生命周期
- **Sandbox**：实际运行的沙箱实例，直接管理 Pod 和 Service
- **SandboxWarmPool**：预热池，预先创建就绪的 Sandbox 以加速分配

---

## 1. Sandbox (核心资源)

| 属性 | 值 |
|------|-----|
| API Group | `agents.x-k8s.io` |
| API Version | `v1alpha1` |
| Scope | Namespaced |
| Short Name | `sandbox` |
| Subresources | `status`, `scale` |

### 1.1 Spec 配置

```yaml
apiVersion: agents.x-k8s.io/v1alpha1
kind: Sandbox
metadata:
  name: my-sandbox
  namespace: default
spec:
  replicas: 1                    # 副本数，仅允许 0 或 1，默认 1
  shutdownTime: "2025-10-28T02:50:00Z"  # 绝对过期时间 (可选)
  shutdownPolicy: Retain         # 过期策略 (可选，默认 Retain)
  podTemplate:                   # Pod 模板 (必填)
    metadata:
      labels: {}
      annotations: {}
    spec:
      containers: [...]          # 容器列表 (必填，至少一个)
      # ... 完整 PodSpec 字段
  volumeClaimTemplates: [...]    # PVC 模板列表 (可选)
```

#### spec.replicas

- **类型**: integer
- **约束**: 最小值 0，最大值 1
- **默认值**: 1
- **说明**: 期望副本数。由于 Sandbox 是单实例模型，仅允许 0（缩容/停止）或 1（运行）。

#### spec.shutdownTime

- **类型**: string (date-time 格式，RFC 3339)
- **必填**: 否
- **说明**: Sandbox 过期的绝对时间。到达后，控制器根据 `shutdownPolicy` 执行清理。不设置则永不过期。

#### spec.shutdownPolicy

- **类型**: string (枚举)
- **默认值**: `Retain`
- **可选值**:

| 值 | 说明 |
|----|------|
| `Retain` | 过期后保留 Sandbox 对象，状态变为 Expired。底层资源 (Pod/Service) 仍会被删除 |
| `Delete` | 过期后直接删除 Sandbox 对象（级联删除 Pod/Service） |

#### spec.podTemplate (必填)

Pod 模板定义，包含 `metadata` 和 `spec` 两部分。

##### podTemplate.metadata

| 字段 | 类型 | 说明 |
|------|------|------|
| `labels` | map[string]string | Pod 标签 |
| `annotations` | map[string]string | Pod 注解 |

##### podTemplate.spec

标准 Kubernetes PodSpec，支持以下字段（仅列出常用项）：

| 字段 | 类型 | 说明 |
|------|------|------|
| `containers` | []Container | **必填**。容器列表，每个容器必须指定 `name` |
| `initContainers` | []Container | 初始化容器列表 |
| `ephemeralContainers` | []EphemeralContainer | 临时容器列表 |
| `volumes` | []Volume | 存储卷列表 |
| `restartPolicy` | string | 重启策略：`Always`、`OnFailure`、`Never` |
| `terminationGracePeriodSeconds` | int64 | 优雅终止宽限期（秒） |
| `activeDeadlineSeconds` | int64 | Pod 活跃截止时间（秒） |
| `nodeName` | string | 指定调度节点 |
| `nodeSelector` | map[string]string | 节点选择器 |
| `affinity` | Affinity | 亲和性/反亲和性规则（node/pod 级别） |
| `tolerations` | []Toleration | 容忍度 |
| `topologySpreadConstraints` | []TopologySpreadConstraint | 拓扑分布约束 |
| `runtimeClassName` | string | 运行时类（如 `gvisor`、`kata`） |
| `priorityClassName` | string | 优先级类名 |
| `priority` | int32 | 优先级数值 |
| `preemptionPolicy` | string | 抢占策略 |
| `serviceAccountName` | string | ServiceAccount 名称 |
| `automountServiceAccountToken` | boolean | 是否自动挂载 ServiceAccount Token |
| `securityContext` | PodSecurityContext | Pod 级别安全上下文 |
| `dnsPolicy` | string | DNS 策略：`ClusterFirst`、`Default`、`ClusterFirstWithHostNet`、`None` |
| `dnsConfig` | PodDNSConfig | 自定义 DNS 配置 |
| `hostNetwork` | boolean | 是否使用主机网络 |
| `hostPID` | boolean | 是否使用主机 PID 命名空间 |
| `hostIPC` | boolean | 是否使用主机 IPC 命名空间 |
| `hostUsers` | boolean | 是否使用主机用户命名空间 |
| `hostname` | string | Pod 主机名 |
| `hostnameOverride` | string | 覆盖主机名 |
| `subdomain` | string | Pod 子域名 |
| `setHostnameAsFQDN` | boolean | 是否将 FQDN 设置为主机名 |
| `shareProcessNamespace` | boolean | 是否共享进程命名空间 |
| `imagePullSecrets` | []LocalObjectReference | 镜像拉取密钥 |
| `overhead` | ResourceList | Pod 额外资源开销 |
| `schedulerName` | string | 调度器名称 |
| `schedulingGates` | []PodSchedulingGate | 调度门控 |
| `os` | PodOS | 操作系统选择 |
| `readinessGates` | []PodReadinessGate | 就绪门控 |
| `resourceClaims` | []PodResourceClaim | 资源声明 |
| `resources` | ResourceRequirements | Pod 级别资源请求/限制 |
| `enableServiceLinks` | boolean | 是否注入 Service 环境变量 |
| `workloadRef` | WorkloadRef | 工作负载引用（含 `name`、`podGroup`、`podGroupReplicaKey`） |

##### Container 常用字段

| 字段 | 类型 | 说明 |
|------|------|------|
| `name` | string | **必填**。容器名称 |
| `image` | string | 容器镜像 |
| `command` | []string | 覆盖 ENTRYPOINT |
| `args` | []string | 覆盖 CMD |
| `env` | []EnvVar | 环境变量 |
| `envFrom` | []EnvFromSource | 从 ConfigMap/Secret 批量导入环境变量 |
| `ports` | []ContainerPort | 容器端口 |
| `resources` | ResourceRequirements | 资源请求和限制 |
| `volumeMounts` | []VolumeMount | 存储卷挂载 |
| `volumeDevices` | []VolumeDevice | 块设备挂载 |
| `livenessProbe` | Probe | 存活探针 |
| `readinessProbe` | Probe | 就绪探针 |
| `startupProbe` | Probe | 启动探针 |
| `lifecycle` | Lifecycle | 生命周期钩子 (postStart/preStop) |
| `securityContext` | SecurityContext | 容器级别安全上下文 |
| `imagePullPolicy` | string | 镜像拉取策略：`Always`、`IfNotPresent`、`Never` |
| `workingDir` | string | 工作目录 |
| `stdin` | boolean | 是否开启 stdin |
| `tty` | boolean | 是否分配 TTY |
| `restartPolicy` | string | 容器重启策略 |
| `resizePolicy` | []ContainerResizePolicy | 资源调整策略 |
| `restartPolicyRules` | []RestartPolicyRule | 基于退出码的重启规则 |

#### spec.volumeClaimTemplates (可选)

PVC 模板列表，用于为 Sandbox 提供持久化存储。

```yaml
volumeClaimTemplates:
  - metadata:
      name: data-volume        # 卷名 (用于 volumeMounts 中引用)
      labels: {}
      annotations: {}
    spec:
      accessModes: ["ReadWriteOnce"]
      resources:
        requests:
          storage: 10Gi
      storageClassName: standard
      volumeMode: Filesystem
      volumeName: ""           # 绑定指定 PV (可选)
      selector: {}             # 选择特定 PV (可选)
      dataSource: {}           # 数据源 (可选)
      dataSourceRef: {}        # 数据源引用 (可选)
```

### 1.2 Status 字段

```yaml
status:
  replicas: 1                          # 实际副本数
  selector: "app=my-sandbox"           # Pod 标签选择器
  service: "my-sandbox"                # 关联 Service 名称
  serviceFQDN: "my-sandbox.default.svc.cluster.local"  # Service FQDN
  podIPs:                              # Pod IP 地址列表
    - "10.0.0.1"
  conditions:                          # 状态条件
    - type: Ready
      status: "True"
      reason: "SandboxReady"
      message: "Sandbox is ready"
      lastTransitionTime: "2025-01-01T00:00:00Z"
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `replicas` | int32 | 实际副本数 |
| `selector` | string | Pod 标签选择器字符串 |
| `service` | string | 关联的 Service 名称 |
| `serviceFQDN` | string | Service 的全限定域名（硬编码 `.cluster.local`） |
| `podIPs` | []string | Pod IP 地址列表（双栈集群可有多个） |
| `conditions` | []Condition | 状态条件数组 |

#### Conditions

| 字段 | 类型 | 说明 |
|------|------|------|
| `type` | string | 条件类型，如 `Ready` |
| `status` | string | `True`、`False`、`Unknown` |
| `reason` | string | 机器可读的原因（CamelCase） |
| `message` | string | 人类可读的消息 |
| `lastTransitionTime` | string (date-time) | 最后一次状态转换时间 |
| `observedGeneration` | int64 | 观察到的资源 generation |

**常见 Condition 状态**:

| Type | Status | Reason | 说明 |
|------|--------|--------|------|
| Ready | True | SandboxReady | Sandbox 正常运行 |
| Ready | False | SandboxExpired | Sandbox 已过期 |
| Ready | False | SandboxNotReady | Sandbox 未就绪 |

### 1.3 完整示例

```yaml
apiVersion: agents.x-k8s.io/v1alpha1
kind: Sandbox
metadata:
  name: code-execution
  namespace: agent-sandbox
spec:
  replicas: 1
  shutdownTime: "2025-12-31T23:59:59Z"
  shutdownPolicy: Delete
  podTemplate:
    metadata:
      labels:
        app: code-execution
    spec:
      runtimeClassName: gvisor
      automountServiceAccountToken: false
      containers:
        - name: runner
          image: python:3.12-slim
          command: ["python", "-m", "http.server", "8080"]
          resources:
            requests:
              cpu: "500m"
              memory: "256Mi"
            limits:
              cpu: "1"
              memory: "512Mi"
          ports:
            - containerPort: 8080
          securityContext:
            runAsNonRoot: true
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
```

---

## 2. SandboxClaim (扩展层 - 声明式资源)

| 属性 | 值 |
|------|-----|
| API Group | `extensions.agents.x-k8s.io` |
| API Version | `v1alpha1` |
| Scope | Namespaced |
| Short Name | `sandboxclaim` |
| Subresources | `status` |

SandboxClaim 是声明式资源，用户通过创建 Claim 来请求一个 Sandbox。控制器根据引用的 SandboxTemplate 自动创建和管理局部的 Sandbox 实例。

### 2.1 Spec 配置

```yaml
apiVersion: extensions.agents.x-k8s.io/v1alpha1
kind: SandboxClaim
metadata:
  name: my-claim
  namespace: default
spec:
  sandboxTemplateRef:              # 模板引用 (必填)
    name: secure-template
  warmpool: default                # 暖池策略 (可选，默认 "default")
  lifecycle:                       # 生命周期 (可选)
    shutdownTime: "2025-10-28T02:50:00Z"
    shutdownPolicy: Retain
```

#### spec.sandboxTemplateRef (必填)

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `name` | string | 是 | 同命名空间下的 SandboxTemplate 名称 |

#### spec.warmpool

- **类型**: string
- **默认值**: `default`
- **说明**: 暖池策略，控制是否从预热池中领取已就绪的 Sandbox 以加速启动

| 值 | 说明 |
|----|------|
| `"default"` | 从所有匹配模板的暖池中选取（默认行为） |
| `"none"` | 不使用暖池，始终创建新的 Sandbox（冷启动） |
| 自定义名称 (如 `"fast-pool"`) | 仅从指定名称的暖池中选取 |

#### spec.lifecycle

生命周期管理配置，控制 Claim 的过期行为。

##### lifecycle.shutdownTime

- **类型**: string (date-time 格式，RFC 3339)
- **必填**: 否
- **说明**: Claim 过期的绝对时间。此时间**不会**传播到底层 Sandbox，而是由 SandboxClaim 控制器在到达时间后执行清理。不设置则永不过期。

##### lifecycle.shutdownPolicy

- **类型**: string (枚举)
- **默认值**: `Retain`
- **可选值**:

| 值 | 说明 |
|----|------|
| `Retain` | 过期后删除底层 Sandbox 资源 (Pod/Service)，但保留 Claim 对象，状态显示 Expired。适合审计场景 |
| `Delete` | 过期后直接删除 Claim（级联删除 Sandbox）。一次性使用场景 |
| `DeleteForeground` | 前台级联删除。Claim 带 `deletionTimestamp` 保留在 API 中，直到底层 Sandbox 和 Pod 完全终止。适合需要观察关闭进度的场景 |

> **注意**: SandboxClaim 的 `shutdownPolicy` 比 Sandbox 多一个 `DeleteForeground` 选项。

### 2.2 Status 字段

```yaml
status:
  sandbox:                            # 关联的 Sandbox 状态
    name: "my-claim-abc12"            # Sandbox 名称
    podIPs:                           # Pod IP 地址
      - "10.0.0.5"
  conditions:
    - type: Ready
      status: "True"
      reason: "SandboxReady"
      message: "Sandbox is ready"
      lastTransitionTime: "2025-01-01T00:00:00Z"
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `sandbox.name` | string | 创建的 Sandbox 名称 |
| `sandbox.podIPs` | []string | 底层 Pod 的 IP 地址列表 |
| `conditions` | []Condition | 状态条件数组 |

**常见 Condition Reason**:

| Reason | 说明 |
|--------|------|
| `SandboxReady` | Sandbox 已就绪 |
| `ClaimExpired` | Claim 已过期（底层资源已清理） |
| `SandboxExpired` | 底层 Sandbox 资源已独立过期 |
| `TemplateNotFound` | 引用的 SandboxTemplate 不存在 |
| `SandboxNotReady` | Sandbox 存在但未就绪 |
| `SandboxMissing` | Sandbox 不存在 |

### 2.3 完整示例

```yaml
apiVersion: extensions.agents.x-k8s.io/v1alpha1
kind: SandboxClaim
metadata:
  name: data-analysis-claim
  namespace: default
spec:
  sandboxTemplateRef:
    name: secure-datascience-template
  warmpool: fast-pool
  lifecycle:
    shutdownTime: "2025-12-31T23:59:59Z"
    shutdownPolicy: DeleteForeground
```

---

## 3. SandboxTemplate (扩展层 - 模板资源)

| 属性 | 值 |
|------|-----|
| API Group | `extensions.agents.x-k8s.io` |
| API Version | `v1alpha1` |
| Scope | Namespaced |
| Short Name | `sandboxtemplate` |
| Subresources | `status` |

SandboxTemplate 定义可复用的 Pod 模板和网络策略。被 SandboxClaim 和 SandboxWarmPool 引用。

### 3.1 Spec 配置

```yaml
apiVersion: extensions.agents.x-k8s.io/v1alpha1
kind: SandboxTemplate
metadata:
  name: secure-template
  namespace: default
spec:
  networkPolicyManagement: Managed   # 网络策略管理方式
  networkPolicy:                     # 自定义网络策略 (可选)
    ingress: [...]
    egress: [...]
  podTemplate:                       # Pod 模板 (必填)
    metadata:
      labels: {}
      annotations: {}
    spec:
      containers: [...]
```

#### spec.networkPolicyManagement

- **类型**: string (枚举)
- **默认值**: `Managed`
- **说明**: 控制器是否自动管理 NetworkPolicy

| 值 | 说明 |
|----|------|
| `Managed` | 控制器确保共享 NetworkPolicy 存在。如果 `networkPolicy` 未指定，自动创建安全默认策略 |
| `Unmanaged` | 控制器跳过 NetworkPolicy 创建，由外部系统（如 Cilium）管理网络 |

#### spec.networkPolicy

- **类型**: object (可选)
- **前提**: `networkPolicyManagement` 为 `Managed` 时生效，`Unmanaged` 时忽略
- **说明**: 自定义网络策略规则。每个 Template 创建一个共享 NetworkPolicy

**行为逻辑**:

| networkPolicyManagement | networkPolicy 字段 | 实际行为 |
|------------------------|--------------------|---------|
| `Managed` (默认) | 未设置 (nil) | 自动创建严格安全默认策略：Ingress 仅允许 Sandbox Router、Egress 仅允许公网（阻止内网 IP、Metadata Server） |
| `Managed` | 已设置 | 使用自定义规则 |
| `Unmanaged` | 任意 | 完全忽略，不创建 NetworkPolicy |

> **注意**: 此 NetworkPolicy 是 Template 级别共享的，更新规则会影响所有引用此模板的现有和未来的 Sandbox。这是标准 Kubernetes NetworkPolicy 的受限子集，`podSelector` 和 `policyTypes` 由控制器管理。

> **警告**: 默认采用 "Default Deny" Ingress 策略。如果 Pod 使用 Sidecar（如 Istio proxy），必须显式在 `ingress` 中允许 Sidecar 端口流量，否则健康检查会失败。

##### networkPolicy.ingress

Ingress 规则列表。为空时阻止所有入站流量。

```yaml
ingress:
  - from:
      - ipBlock:
          cidr: "10.0.0.0/8"
          except: ["10.0.0.5/32"]
      - namespaceSelector:
          matchLabels:
            purpose: monitoring
      - podSelector:
          matchLabels:
            role: proxy
    ports:
      - protocol: TCP
        port: 8080
        endPort: 8090    # 端口范围 (可选)
```

##### networkPolicy.egress

Egress 规则列表。为空时阻止所有出站流量。

```yaml
egress:
  - to:
      - ipBlock:
          cidr: "0.0.0.0/0"
          except:
            - "10.0.0.0/8"
            - "172.16.0.0/12"
            - "192.168.0.0/16"
    ports:
      - protocol: TCP
        port: 443
```

#### spec.podTemplate (必填)

Pod 模板，与 Sandbox 的 `podTemplate` 结构完全相同。参见 [Sandbox podTemplate](#podtemplate-必填)。

**特别说明**:
- 如果 `automountServiceAccountToken` 未指定，**默认为 false**（安全默认值）
- 控制器会自动注入标签 `agents.x-k8s.io/claim-uid` 到 Pod

### 3.2 Status 字段

```yaml
status: {}  # 当前为空
```

### 3.3 完整示例

```yaml
apiVersion: extensions.agents.x-k8s.io/v1alpha1
kind: SandboxTemplate
metadata:
  name: secure-datascience-template
  namespace: default
spec:
  networkPolicyManagement: Managed
  networkPolicy:
    ingress:
      - from:
          - podSelector:
              matchLabels:
                role: sandbox-router
        ports:
          - protocol: TCP
            port: 8080
    egress:
      - to:
          - ipBlock:
              cidr: "0.0.0.0/0"
              except:
                - "10.0.0.0/8"
                - "172.16.0.0/12"
                - "192.168.0.0/16"
                - "169.254.169.254/32"
        ports:
          - protocol: TCP
            port: 443
          - protocol: TCP
            port: 80
  podTemplate:
    metadata:
      labels:
        template: secure-datascience
    spec:
      runtimeClassName: gvisor
      automountServiceAccountToken: false
      containers:
        - name: datascience
          image: python:3.12-slim
          command: ["sleep", "infinity"]
          resources:
            requests:
              cpu: "500m"
              memory: "512Mi"
            limits:
              cpu: "2"
              memory: "2Gi"
          securityContext:
            runAsNonRoot: true
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: ["ALL"]
```

---

## 4. SandboxWarmPool (扩展层 - 暖池资源)

| 属性 | 值 |
|------|-----|
| API Group | `extensions.agents.x-k8s.io` |
| API Version | `v1alpha1` |
| Scope | Namespaced |
| Short Name | `swp` |
| Subresources | `status`, `scale` |
| Printer Columns | `Ready` (readyReplicas), `Age` |

预热池维护一组已就绪的 Sandbox，当 SandboxClaim 请求时可以直接领取（热路径），避免冷启动延迟。

### 4.1 Spec 配置

```yaml
apiVersion: extensions.agents.x-k8s.io/v1alpha1
kind: SandboxWarmPool
metadata:
  name: fast-pool
  namespace: default
spec:
  replicas: 5                       # 预热 Sandbox 数量 (必填)
  sandboxTemplateRef:               # 模板引用 (必填)
    name: secure-template
  updateStrategy:                   # 更新策略 (可选)
    type: OnReplenish
```

#### spec.replicas (必填)

- **类型**: integer
- **约束**: 最小值 0
- **说明**: 期望的预热 Sandbox 数量。可通过 HPA 自动调整。SandboxClaim 从池中领取后，控制器会自动补充新实例。

#### spec.sandboxTemplateRef (必填)

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `name` | string | 是 | 同命名空间下的 SandboxTemplate 名称 |

#### spec.updateStrategy (可选)

模板更新时的处理策略。

##### updateStrategy.type

- **类型**: string (枚举)
- **默认值**: `OnReplenish`
- **说明**: 当 SandboxTemplate 的 PodTemplate 规格变更时，如何处理池中已过时的 Sandbox

| 值 | 说明 |
|----|------|
| `OnReplenish` | **默认**。过时的 Sandbox 仅在手动删除或被 SandboxClaim 领取后补充新实例时替换 |
| `Recreate` | 立即删除所有过时的 Sandbox 并重建，确保池中始终是最新配置。仅适用于 PodTemplate spec 变更，annotations/labels 变更不触发重建 |

### 4.2 Status 字段

```yaml
status:
  replicas: 5               # 池中 Sandbox 总数
  readyReplicas: 4          # 已就绪的 Sandbox 数量
  selector: "app=fast-pool" # Pod 标签选择器
```

| 字段 | 类型 | 说明 |
|------|------|------|
| `replicas` | int32 | 池中 Sandbox 总数 |
| `readyReplicas` | int32 | 已就绪（Ready）的 Sandbox 数量 |
| `selector` | string | Pod 标签选择器字符串 |

### 4.3 完整示例

```yaml
apiVersion: extensions.agents.x-k8s.io/v1alpha1
kind: SandboxWarmPool
metadata:
  name: fast-pool
  namespace: default
spec:
  replicas: 10
  sandboxTemplateRef:
    name: secure-template
  updateStrategy:
    type: Recreate
```

---

## 5. 字段对比与选择指南

### 5.1 ShutdownPolicy 对比

| 特性 | Sandbox | SandboxClaim |
|------|---------|-------------|
| `Delete` | 删除 Sandbox 对象 | 删除 Claim 对象（级联） |
| `Retain` | 保留 Sandbox，标记 Expired | 保留 Claim，删除底层 Sandbox，标记 Expired |
| `DeleteForeground` | 不支持 | 前台级联删除，Claim 保留到资源完全终止 |

### 5.2 何时使用哪种资源

| 场景 | 推荐资源 | 说明 |
|------|---------|------|
| 直接管理单个沙箱 | Sandbox | 最底层控制，适合控制器/操作符使用 |
| 声明式请求沙箱 | SandboxClaim | 适合用户/应用层使用，自动管理生命周期 |
| 需要快速启动 | SandboxClaim + SandboxWarmPool | 从预热池热领取，避免冷启动延迟 |
| 可复用配置模板 | SandboxTemplate | 多个 Claim/Pool 共享同一配置 |

### 5.3 暖池策略选择

| warmpool 值 | 行为 | 适用场景 |
|-------------|------|---------|
| `default` | 从所有匹配模板的暖池中选取 | 通用场景（默认） |
| `none` | 不使用暖池，冷启动 | 无暖池或需要最新配置时 |
| 自定义名称 | 仅从指定暖池选取 | 需要特定暖池（如 GPU 暖池、高内存暖池） |

---

## 6. 控制器注入的标签和注解

| 键 | 类型 | 说明 |
|----|------|------|
| `agents.x-k8s.io/claim-uid` | Label | 注入到 Pod，标识拥有该 Pod 的 Claim UID |
| `agents.x-k8s.io/pod-name` | Annotation | 追踪从暖池领取的 Pod 名称 |
| `agents.x-k8s.io/sandbox-template-ref` | Annotation | 追踪 SandboxTemplate 引用 |
| `agents.x-k8s.io/sandbox-pod-template-hash` | Label | Pod 模板哈希，用于版本管理 |
| `agents.x-k8s.io/controller-first-observed-at` | Annotation | 控制器首次观测时间（可观测性） |
| `agents.x-k8s.io/trace-context` | Annotation | 分布式追踪上下文传播 |

---

## 7. RBAC 权限要求

控制器所需的 RBAC 权限（参见 `permissions/role.yaml`）：

```yaml
# SandboxClaim 和 SandboxTemplate 操作权限
apiGroups: ["extensions.agents.x-k8s.io"]
resources: ["sandboxclaims", "sandboxtemplates"]
verbs: ["create", "delete", "get", "list", "patch", "update", "watch"]

# SandboxClaim 状态子资源
apiGroups: ["extensions.agents.x-k8s.io"]
resources: ["sandboxclaims/status"]
verbs: ["get", "patch", "update"]

# Sandbox 资源（只读）
apiGroups: ["agents.x-k8s.io"]
resources: ["sandboxes"]
verbs: ["get", "list", "watch"]
```
