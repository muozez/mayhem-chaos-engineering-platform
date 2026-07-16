# 💀 Mayhem Chaos Engineering Platform

> **Break production. Safely.**  
> A Kubernetes-native Chaos Engineering engine designed to inject controlled failures, evaluate real-time safety guardrails, and execute automatic rollbacks.

---

## 🚀 Nedir & Ne İşe Yarar? (What is Mayhem?)

**Mayhem**, sistemlerinizin karmaşık ortamlarda ve beklenmedik hata koşullarında nasıl tepki verdiğini ölçmek için tasarlanmış Kubernetes-native bir **Chaos Engineering** platformudur. 

Altyapınızın dayanıklılığını (resilience) test etmek için;
* **Pod Hataları**: Pod'ları aniden durdurma (PodKill).
* **Kaynak Stresleri**: CPU ve Bellek stres testleri (CPUStress, MemoryStress).
* **Ağ Kesintileri**: Paket kaybı, gecikme ve DNS sorunları enjekte etme (NetworkLatency, PacketLoss, DNSFailure).
* **Düğüm Arızaları**: Node cordon ve drain operasyonları.

gibi birçok arıza senaryosunu güvenli sınırlar (Guardrails) ve otomatik geri dönüş (Auto-Rollback) mekanizmalarıyla çalıştırır.

---

## ✨ Öne Çıkan Özellikler (Features)

* 🛡️ **Güvenlik Politikaları (ChaosPolicy)**: Deneylerin etki alanını (Blast Radius) sınırlayın. Belirli Namespace'leri, etiketleri ve kritik düğüm gruplarını koruyun.
* ⏰ **Zamanlanmış Kaos (ChaosSchedule)**: Cron tanımları ile periyodik dayanıklılık testleri oluşturun (Concurrency policy desteği ile: Allow, Forbid, Replace).
* 💻 **Gerçek Zamanlı WebSocket Dashboard**: React tabanlı, Tailwind CSS v4 ve Outfit fontu ile zenginleştirilmiş modern, dinamik ve karanlık tema (dark mode) yönetim paneli.
* ⚡ **Otomatik Kurtarma**: Bir hata süresi dolduğunda veya güvenlik sınırı aşıldığında sistem durumunu otomatik olarak eski haline döndürür.

---

## 🏗️ Mimari (Architecture)

Mayhem, modüler ve Kubernetes CRD (Custom Resource Definition) tabanlı bir mimariye sahiptir.

```mermaid
graph TD
    User([Platform Operator]) -->|CLI / UI| Dashboard[WebSocket Dashboard]
    Dashboard -->|Kubernetes API| K8sAPI[K8s API Server]
    
    subgraph Controller Manager
        Reconciler[Experiment Reconciler]
        SchedReconciler[Schedule Reconciler]
        SafetyValidator[Safety Validator]
        Engine[Fault Injection Engine]
    end

    K8sAPI -->|Watch Events| SchedReconciler
    K8sAPI -->|Watch Events| Reconciler
    
    Reconciler -->|1. Validate Spec| SafetyValidator
    SafetyValidator -->|Fetch Guardrails| K8sAPI
    Reconciler -->|2. Inject Fault| Engine
    Engine -->|Target Resolve| TargetPods[(Target Pods / Nodes)]
    Reconciler -->|3. Auto-Rollback| Engine
```

### Klasör Yapısı (Directory Layout)
* 📁 `api/v1alpha1/`: Mayhem Kubernetes kaynak modelleri (`ChaosExperiment`, `ChaosSchedule`, `ChaosPolicy`, `ChaosTemplate`).
* 📁 `cmd/`: Giriş noktaları (`controller` ana yöneticisi ve `mayhem` CLI aracı).
* 📁 `internal/`:
  * 📁 `actions/`: Kaos enjeksiyon eylemlerinin kod kütüphanesi (podkill, stress, network, vb.).
  * 📁 `controller/`: Kubernetes reconciler döngüleri.
  * 📁 `dashboard/`: WebSocket entegrasyonlu API sunucusu ve gömülü (embedded) React SPA arayüzü (`web/` klasörü).
  * 📁 `scheduler/`: Cron zamanlayıcı motoru.
  * 📁 `safety/`: Dinamik ve statik sınır politikası doğrulayıcısı.

---

## 🛠️ Kurulum ve Çalıştırma (Installation & Running)

### Gereksinimler
* Kubernetes Cluster (Minikube, Kind vb.)
* Go `1.26+`
* Node.js & npm (Dashboard derlemesi için)

### 1. CRD Tanımlarını Yükleyin
Mayhem custom kaynak tanımlarını cluster'ınıza uygulayın:
```bash
make install
```

### 2. Projeyi Derleyin
Tüm ikili dosyaları (CLI, Controller ve React UI) derlemek için:
```bash
make build
```

### 3. Controller'ı Başlatın
Kaos döngüsünü yöneten controller'ı çalıştırın:
```bash
./bin/controller
```

### 4. Dashboard Arayüzünü Başlatın
Görsel yönetim panelini açmak için:
```bash
./bin/mayhem dashboard --port 8082
```
Tarayıcınızdan `http://localhost:8082` adresine giderek real-time WebSocket bağlantısıyla sistemi yönetebilirsiniz!

---

## 💻 Geliştirici Adımları (Development Workflow)

Mayhem projesine katkıda bulunurken veya yeni bir özellik eklerken aşağıdaki adımları izleyin:

### Web Arayüzünde Geliştirme Yapmak
1. `internal/dashboard/web` klasörüne gidin:
   ```bash
   cd internal/dashboard/web
   ```
2. Bağımlılıkları yükleyin ve yerel geliştirme sunucusunu başlatın:
   ```bash
   npm install
   npm run dev
   ```
3. Arayüzde yaptığınız değişiklikler bittiğinde prod build'i almak için üst dizinde `make build` çalıştırmanız yeterlidir. (Vite dist çıktıları otomatik olarak Go binary'sine gömülecektir).

### Yeni Bir Kaos Eylemi Ekleme
1. `internal/actions/` altında yeni eyleminizin mantığını tanımlayın.
2. Yazdığınız eylemi `internal/actions/factory.go` dosyasına kaydedin.
3. Eylemi tetikleyecek güvenlik kurallarını `internal/safety/validator.go` dosyasına ekleyin.

### Testleri Çalıştırma
```bash
make test
```

---

## 📜 Lisans (License)
Bu proje MIT lisansı altında lisanslanmıştır. Detaylar için lisans dosyasına göz atabilirsiniz.
