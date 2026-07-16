import React, { useState, useEffect, useRef } from 'react';

export default function App() {
  const [activeTab, setActiveTab] = useState('experiments'); // experiments, schedules, policies, events
  const [stats, setStats] = useState({
    totalExperiments: 0,
    activeExperiments: 0,
    completedExperiments: 0,
    failedExperiments: 0,
  });
  const [experiments, setExperiments] = useState([]);
  const [schedules, setSchedules] = useState([]);
  const [policies, setPolicies] = useState([]);
  const [events, setEvents] = useState([]);
  const [namespaces, setNamespaces] = useState(['default']);
  const [workloads, setWorkloads] = useState({
    Deployments: [],
    StatefulSets: [],
    DaemonSets: [],
    Pods: [],
  });

  // Form states for creating experiment
  const [formName, setFormName] = useState('');
  const [formNamespace, setFormNamespace] = useState('default');
  const [formKind, setFormKind] = useState('Deployment');
  const [formTargetName, setFormTargetName] = useState('');
  const [formAction, setFormAction] = useState('PodKill');
  const [formDuration, setFormDuration] = useState('30s');
  const [formMaxPods, setFormMaxPods] = useState('1');
  const [formCpuLoad, setFormCpuLoad] = useState('');
  const [formMemSize, setFormMemSize] = useState('');
  const [formLatency, setFormLatency] = useState('');

  // Form states for creating schedule
  const [schedFormName, setSchedFormName] = useState('');
  const [schedFormCron, setSchedFormCron] = useState('*/5 * * * *');
  const [schedFormConcurrency, setSchedFormConcurrency] = useState('Allow');
  
  // Connection state
  const [wsConnected, setWsConnected] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const wsRef = useRef(null);

  // WebSocket URL resolution
  const getWSUrl = () => {
    const loc = window.location;
    let newUri = 'ws:';
    if (loc.protocol === 'https:') {
      newUri = 'wss:';
    }
    // If running dev server on 5173, point to backend on 8082
    if (loc.port === '5173') {
      return `${newUri}//${loc.hostname}:8082/api/ws`;
    }
    return `${newUri}//${loc.host}/api/ws`;
  };

  const getHttpUrl = (path) => {
    const loc = window.location;
    if (loc.port === '5173') {
      return `http://${loc.hostname}:8082${path}`;
    }
    return path;
  };

  useEffect(() => {
    // Initial fetch for namespaces & workloads
    fetchNamespaces();
    fetchWorkloads('default');

    // Connect WebSocket
    const connectWS = () => {
      const url = getWSUrl();
      const ws = new WebSocket(url);
      wsRef.current = ws;

      ws.onopen = () => {
        setWsConnected(true);
        setErrorMsg('');
      };

      ws.onmessage = (event) => {
        try {
          const data = JSON.parse(event.data);
          if (data.type === 'update') {
            const payload = data.payload;
            if (payload.stats) setStats(payload.stats);
            if (payload.experiments) setExperiments(payload.experiments);
            if (payload.schedules) setSchedules(payload.schedules);
            if (payload.policies) setPolicies(payload.policies);
            if (payload.events) setEvents(payload.events);
          }
        } catch (e) {
          console.error('Error parsing WebSocket message:', e);
        }
      };

      ws.onclose = () => {
        setWsConnected(false);
        // Retry connection after 3 seconds
        setTimeout(connectWS, 3000);
      };

      ws.onerror = (err) => {
        console.error('WebSocket error:', err);
      };
    };

    connectWS();

    return () => {
      if (wsRef.current) wsRef.current.close();
    };
  }, []);

  const fetchNamespaces = async () => {
    try {
      const res = await fetch(getHttpUrl('/api/cluster/namespaces'));
      if (res.ok) {
        const data = await res.json();
        setNamespaces(data || ['default']);
      }
    } catch (e) {
      console.error(e);
    }
  };

  const fetchWorkloads = async (ns) => {
    try {
      const res = await fetch(getHttpUrl(`/api/cluster/workloads?namespace=${ns}`));
      if (res.ok) {
        const data = await res.json();
        setWorkloads(data || { Deployments: [], StatefulSets: [], DaemonSets: [], Pods: [] });
      }
    } catch (e) {
      console.error(e);
    }
  };

  const handleNamespaceChange = (ns) => {
    setFormNamespace(ns);
    fetchWorkloads(ns);
  };

  const executeAction = async (endpoint, method = 'POST', body = null) => {
    try {
      const options = { method };
      if (body) {
        options.headers = { 'Content-Type': 'application/json' };
        options.body = JSON.stringify(body);
      }
      const res = await fetch(getHttpUrl(endpoint), options);
      if (!res.ok) {
        const errData = await res.json();
        throw new Error(errData.error || 'Request failed');
      }
      return await res.json();
    } catch (err) {
      setErrorMsg(err.message);
      setTimeout(() => setErrorMsg(''), 5000);
    }
  };

  const submitExperiment = async (e) => {
    e.preventDefault();
    const config = {};
    if (formCpuLoad) config.cpuLoad = parseInt(formCpuLoad);
    if (formMemSize) config.memorySize = formMemSize;
    if (formLatency) config.latency = formLatency;

    const payload = {
      metadata: {
        name: formName,
        namespace: formNamespace,
      },
      spec: {
        target: {
          kind: formKind,
          name: formTargetName === 'all' ? '' : formTargetName,
          namespace: formNamespace,
        },
        action: {
          type: formAction,
          duration: formDuration,
          config,
        },
        safety: {
          maxAffectedPods: formMaxPods,
        },
      },
    };

    const res = await executeAction('/api/experiments', 'POST', payload);
    if (res) {
      setFormName('');
      setFormCpuLoad('');
      setFormMemSize('');
      setFormLatency('');
    }
  };

  const submitSchedule = async (e) => {
    e.preventDefault();
    const config = {};
    if (formCpuLoad) config.cpuLoad = parseInt(formCpuLoad);
    if (formMemSize) config.memorySize = formMemSize;
    if (formLatency) config.latency = formLatency;

    const payload = {
      metadata: {
        name: schedFormName,
        namespace: formNamespace,
      },
      spec: {
        schedule: schedFormCron,
        concurrencyPolicy: schedFormConcurrency,
        experimentSpec: {
          target: {
            kind: formKind,
            name: formTargetName === 'all' ? '' : formTargetName,
            namespace: formNamespace,
          },
          action: {
            type: formAction,
            duration: formDuration,
            config,
          },
          safety: {
            maxAffectedPods: formMaxPods,
          },
        },
      },
    };

    const res = await executeAction('/api/schedules', 'POST', payload);
    if (res) {
      setSchedFormName('');
    }
  };

  const stopExperiment = async (ns, name) => {
    if (confirm(`Stop chaos injection and roll back ${name}?`)) {
      await executeAction(`/api/experiments/${ns}/${name}/stop`, 'POST');
    }
  };

  const deleteExperiment = async (ns, name) => {
    if (confirm(`Delete experiment history for ${name}?`)) {
      await executeAction(`/api/experiments/${ns}/${name}`, 'DELETE');
    }
  };

  const toggleSchedule = async (sched) => {
    const ns = sched.metadata.namespace;
    const name = sched.metadata.name;
    const isSuspended = sched.spec.suspend;
    const endpoint = `/api/schedules/${ns}/${name}/${isSuspended ? 'resume' : 'pause'}`;
    await executeAction(endpoint, 'POST');
  };

  const deleteSchedule = async (ns, name) => {
    if (confirm(`Delete schedule ${name}?`)) {
      await executeAction(`/api/schedules/${ns}/${name}`, 'DELETE');
    }
  };

  const deletePolicy = async (ns, name) => {
    if (confirm(`Delete safety policy ${name}?`)) {
      await executeAction(`/api/policies/${ns}/${name}`, 'DELETE');
    }
  };

  const triggerManualRefresh = async () => {
    await executeAction('/api/metrics', 'GET'); // just to query backend
  };

  // Helper lists based on Kind select
  const getWorkloadOptions = () => {
    if (formKind === 'Namespace') {
      return [{ value: 'all', label: '(Entire Namespace)' }];
    }
    const list = workloads[`${formKind}s`] || [];
    return [
      { value: 'all', label: '-- Select Workload (or default to all) --' },
      ...list.map((w) => ({ value: w, label: w })),
    ];
  };

  return (
    <div className="min-h-screen flex flex-col antialiased bg-[#090a0f] text-slate-200">
      {/* Navbar */}
      <nav className="glass border-b border-white/5 py-4 px-6 sticky top-0 z-40">
        <div className="max-w-7xl mx-auto flex justify-between items-center">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-tr from-red-600 to-red-400 flex items-center justify-center font-bold text-white text-xl tracking-tight shadow-lg shadow-red-500/20">
              M
            </div>
            <div>
              <h1 className="text-xl font-bold text-white tracking-tight flex items-center gap-1.5">
                Mayhem <span className="text-xs bg-red-500/10 text-red-500 px-2 py-0.5 rounded-full border border-red-500/20">v0.2</span>
              </h1>
              <p className="text-xs text-slate-400">Break production. Safely.</p>
            </div>
          </div>

          <div className="flex items-center gap-4">
            <button
              onClick={triggerManualRefresh}
              className="px-3 py-1.5 rounded-lg text-sm bg-white/5 hover:bg-white/10 text-white transition flex items-center gap-2"
            >
              <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 1121.228 10H18.228" />
              </svg>
              Refresh
            </button>
            <div
              className={`flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs border ${
                wsConnected
                  ? 'bg-emerald-500/10 text-emerald-400 border-emerald-500/20'
                  : 'bg-red-500/10 text-red-400 border-red-500/20 animate-pulse'
              }`}
            >
              <span className={`w-2 h-2 rounded-full ${wsConnected ? 'bg-emerald-400' : 'bg-red-400'}`} />
              {wsConnected ? 'Live Connection' : 'Disconnected'}
            </div>
          </div>
        </div>
      </nav>

      {/* Main Container */}
      <main className="flex-1 max-w-7xl w-full mx-auto p-6 space-y-6">
        {errorMsg && (
          <div className="p-4 bg-red-500/15 border border-red-500/30 rounded-xl text-red-400 text-sm flex justify-between items-center glow-red">
            <span>{errorMsg}</span>
            <button onClick={() => setErrorMsg('')} className="text-red-400 hover:text-white font-bold">×</button>
          </div>
        )}

        {/* Stats Grid */}
        <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
          <div className="glass p-5 rounded-2xl flex flex-col justify-between">
            <span className="text-slate-400 text-sm font-medium">Active Experiments</span>
            <div className="flex items-baseline justify-between mt-2">
              <span className="text-3xl font-bold text-white">{stats.activeExperiments}</span>
              <span className="text-xs text-red-500 bg-red-500/10 px-2 py-0.5 rounded border border-red-500/10">Running</span>
            </div>
          </div>
          <div className="glass p-5 rounded-2xl flex flex-col justify-between">
            <span className="text-slate-400 text-sm font-medium">Completed Experiments</span>
            <div className="flex items-baseline justify-between mt-2">
              <span className="text-3xl font-bold text-emerald-400">{stats.completedExperiments}</span>
              <span className="text-xs text-emerald-400 bg-emerald-500/10 px-2 py-0.5 rounded border border-emerald-500/10">Success</span>
            </div>
          </div>
          <div className="glass p-5 rounded-2xl flex flex-col justify-between">
            <span className="text-slate-400 text-sm font-medium">Failed / Rolledback</span>
            <div className="flex items-baseline justify-between mt-2">
              <span className="text-3xl font-bold text-amber-500">{stats.failedExperiments}</span>
              <span className="text-xs text-amber-500 bg-amber-500/10 px-2 py-0.5 rounded border border-amber-500/10">Recovered</span>
            </div>
          </div>
          <div className="glass p-5 rounded-2xl flex flex-col justify-between">
            <span className="text-slate-400 text-sm font-medium">Total Experiments</span>
            <div className="flex items-baseline justify-between mt-2">
              <span className="text-3xl font-bold text-white">{stats.totalExperiments}</span>
              <span className="text-xs text-slate-400 bg-white/5 px-2 py-0.5 rounded border border-white/5">History</span>
            </div>
          </div>
        </div>

        {/* Dashboard Tabs & Action panel */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          {/* Main Content Area: Tabs */}
          <div className="lg:col-span-2 space-y-6">
            {/* Tab selector */}
            <div className="flex gap-2 p-1.5 bg-white/5 rounded-xl border border-white/5 w-fit">
              <button
                onClick={() => setActiveTab('experiments')}
                className={`px-4 py-2 rounded-lg text-sm font-semibold transition ${
                  activeTab === 'experiments' ? 'bg-red-500 text-white' : 'text-slate-400 hover:text-white'
                }`}
              >
                Chaos Experiments
              </button>
              <button
                onClick={() => setActiveTab('schedules')}
                className={`px-4 py-2 rounded-lg text-sm font-semibold transition ${
                  activeTab === 'schedules' ? 'bg-red-500 text-white' : 'text-slate-400 hover:text-white'
                }`}
              >
                Schedules
              </button>
              <button
                onClick={() => setActiveTab('policies')}
                className={`px-4 py-2 rounded-lg text-sm font-semibold transition ${
                  activeTab === 'policies' ? 'bg-red-500 text-white' : 'text-slate-400 hover:text-white'
                }`}
              >
                Safety Policies
              </button>
              <button
                onClick={() => setActiveTab('events')}
                className={`px-4 py-2 rounded-lg text-sm font-semibold transition ${
                  activeTab === 'events' ? 'bg-red-500 text-white' : 'text-slate-400 hover:text-white'
                }`}
              >
                Live Event Feed
              </button>
            </div>

            {/* TAB CONTENT: Experiments */}
            {activeTab === 'experiments' && (
              <div className="space-y-6">
                {/* Active Experiments */}
                <div className="glass rounded-2xl overflow-hidden border border-white/5">
                  <div className="p-5 border-b border-white/5 flex justify-between items-center">
                    <h2 className="text-lg font-bold text-white flex items-center gap-2">
                      <span className="w-2.5 h-2.5 rounded-full bg-red-500 animate-ping"></span>
                      Active Chaos Experiments
                    </h2>
                  </div>
                  <div className="overflow-x-auto">
                    <table class="w-full text-left border-collapse">
                      <thead>
                        <tr className="bg-white/5 text-slate-400 text-xs font-semibold uppercase tracking-wider">
                          <th className="p-4">Name</th>
                          <th className="p-4">Action</th>
                          <th className="p-4">Target</th>
                          <th className="p-4">Phase</th>
                          <th className="p-4 text-right">Actions</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-white/5 text-sm">
                        {experiments.filter(e => ['Running', 'Pending', 'Validating', 'Rollback'].includes(e.status?.phase || 'Pending')).length === 0 ? (
                          <tr>
                            <td colSpan="5" className="p-6 text-center text-slate-400 italic">No running chaos experiments</td>
                          </tr>
                        ) : (
                          experiments
                            .filter(e => ['Running', 'Pending', 'Validating', 'Rollback'].includes(e.status?.phase || 'Pending'))
                            .map((exp) => (
                              <tr key={exp.metadata.uid} className="hover:bg-white/5 transition">
                                <td className="p-4 font-semibold text-white">{exp.metadata.name}</td>
                                <td className="p-4">
                                  <span className="bg-red-500/10 text-red-500 border border-red-500/10 px-2 py-0.5 rounded text-xs">
                                    {exp.spec.action.type}
                                  </span>
                                </td>
                                <td className="p-4 text-slate-400 font-mono text-xs">
                                  {exp.spec.target.kind}/{exp.spec.target.name || '(all)'} ({exp.metadata.namespace})
                                </td>
                                <td className="p-4">
                                  <span className="bg-amber-500/10 text-amber-500 border border-amber-500/10 px-2 py-0.5 rounded text-xs">
                                    {exp.status?.phase || 'Pending'}
                                  </span>
                                </td>
                                <td className="p-4 text-right">
                                  <button
                                    onClick={() => stopExperiment(exp.metadata.namespace, exp.metadata.name)}
                                    className="px-3 py-1.5 bg-amber-500/10 text-amber-500 hover:bg-amber-500/20 border border-amber-500/20 rounded-lg text-xs transition"
                                  >
                                    STOP / ROLLBACK
                                  </button>
                                </td>
                              </tr>
                            ))
                        )}
                      </tbody>
                    </table>
                  </div>
                </div>

                {/* History */}
                <div className="glass rounded-2xl overflow-hidden border border-white/5">
                  <div className="p-5 border-b border-white/5 flex justify-between items-center">
                    <h2 className="text-lg font-bold text-white">Execution History</h2>
                  </div>
                  <div className="overflow-x-auto">
                    <table class="w-full text-left border-collapse">
                      <thead>
                        <tr className="bg-white/5 text-slate-400 text-xs font-semibold uppercase tracking-wider">
                          <th className="p-4">Name</th>
                          <th className="p-4">Action</th>
                          <th className="p-4">Target</th>
                          <th className="p-4">Phase</th>
                          <th className="p-4">Message</th>
                          <th className="p-4 text-right">Actions</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-white/5 text-sm">
                        {experiments.filter(e => ['Completed', 'Failed'].includes(e.status?.phase)).length === 0 ? (
                          <tr>
                            <td colSpan="6" className="p-6 text-center text-slate-400 italic">No historical experiments</td>
                          </tr>
                        ) : (
                          experiments
                            .filter(e => ['Completed', 'Failed'].includes(e.status?.phase))
                            .map((exp) => (
                              <tr key={exp.metadata.uid} className="hover:bg-white/5 transition">
                                <td className="p-4 font-semibold text-white">{exp.metadata.name}</td>
                                <td className="p-4">
                                  <span className="bg-white/5 px-2 py-0.5 rounded text-xs">{exp.spec.action.type}</span>
                                </td>
                                <td className="p-4 text-slate-400 font-mono text-xs">
                                  {exp.spec.target.kind}/{exp.spec.target.name || '(all)'} ({exp.metadata.namespace})
                                </td>
                                <td className="p-4">
                                  <span
                                    className={`border px-2 py-0.5 rounded text-xs ${
                                      exp.status?.phase === 'Completed'
                                        ? 'text-emerald-400 bg-emerald-500/10 border-emerald-500/10'
                                        : 'text-red-400 bg-red-500/10 border-red-500/10'
                                    }`}
                                  >
                                    {exp.status?.phase}
                                  </span>
                                </td>
                                <td className="p-4 text-slate-400 text-xs truncate max-w-xs" title={exp.status?.message}>
                                  {exp.status?.message}
                                </td>
                                <td className="p-4 text-right">
                                  <button
                                    onClick={() => deleteExperiment(exp.metadata.namespace, exp.metadata.name)}
                                    className="text-slate-400 hover:text-red-400 transition"
                                  >
                                    <svg className="w-4 h-4 inline" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                      <path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
                                    </svg>
                                  </button>
                                </td>
                              </tr>
                            ))
                        )}
                      </tbody>
                    </table>
                  </div>
                </div>
              </div>
            )}

            {/* TAB CONTENT: Schedules */}
            {activeTab === 'schedules' && (
              <div className="glass rounded-2xl overflow-hidden border border-white/5">
                <div className="p-5 border-b border-white/5 flex justify-between items-center">
                  <h2 className="text-lg font-bold text-white">Chaos Schedules</h2>
                </div>
                <div className="overflow-x-auto">
                  <table class="w-full text-left border-collapse">
                    <thead>
                      <tr className="bg-white/5 text-slate-400 text-xs font-semibold uppercase tracking-wider">
                        <th className="p-4">Name</th>
                        <th className="p-4">Cron Expression</th>
                        <th className="p-4">TemplateRef / Spec</th>
                        <th className="p-4">Status</th>
                        <th className="p-4 text-right">Actions</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-white/5 text-sm">
                      {schedules.length === 0 ? (
                        <tr>
                          <td colSpan="5" className="p-6 text-center text-slate-400 italic">No schedules configured</td>
                        </tr>
                      ) : (
                        schedules.map((sched) => (
                          <tr key={sched.metadata.uid} className="hover:bg-white/5 transition">
                            <td className="p-4 font-semibold text-white">{sched.metadata.name}</td>
                            <td className="p-4 font-mono text-xs">{sched.spec.schedule}</td>
                            <td className="p-4 text-xs text-slate-400">
                              {sched.spec.templateRef ? `Template: ${sched.spec.templateRef}` : 'Inline ExperimentSpec'}
                            </td>
                            <td className="p-4">
                              <span
                                className={`px-2 py-0.5 rounded text-xs border ${
                                  sched.spec.suspend
                                    ? 'bg-amber-500/10 text-amber-500 border-amber-500/10'
                                    : 'bg-emerald-500/10 text-emerald-400 border-emerald-500/10'
                                }`}
                              >
                                {sched.spec.suspend ? 'Suspended' : 'Active'}
                              </span>
                            </td>
                            <td className="p-4 text-right space-x-2">
                              <button
                                onClick={() => toggleSchedule(sched)}
                                className={`px-3 py-1.5 rounded-lg text-xs font-semibold border transition ${
                                  sched.spec.suspend
                                    ? 'bg-emerald-500/10 text-emerald-400 hover:bg-emerald-500/20 border-emerald-500/20'
                                    : 'bg-amber-500/10 text-amber-500 hover:bg-amber-500/20 border-amber-500/20'
                                }`}
                              >
                                {sched.spec.suspend ? 'Resume' : 'Pause'}
                              </button>
                              <button
                                onClick={() => deleteSchedule(sched.metadata.namespace, sched.metadata.name)}
                                className="text-slate-400 hover:text-red-400 transition"
                              >
                                <svg className="w-4 h-4 inline" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
                                </svg>
                              </button>
                            </td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            )}

            {/* TAB CONTENT: Policies */}
            {activeTab === 'policies' && (
              <div className="glass rounded-2xl overflow-hidden border border-white/5">
                <div className="p-5 border-b border-white/5 flex justify-between items-center">
                  <h2 className="text-lg font-bold text-white">Active Safety Policies</h2>
                </div>
                <div className="p-5 grid grid-cols-1 md:grid-cols-2 gap-4">
                  {policies.length === 0 ? (
                    <div className="col-span-2 text-center py-6 text-slate-400 italic">
                      No safety policies registered. Mayhem is running without safety boundary constraints.
                    </div>
                  ) : (
                    policies.map((p) => (
                      <div key={p.metadata.uid} className="p-4 bg-white/5 rounded-2xl border border-white/5 space-y-3 relative group">
                        <button
                          onClick={() => deletePolicy(p.metadata.namespace, p.metadata.name)}
                          className="absolute top-4 right-4 text-slate-400 hover:text-red-400 transition"
                        >
                          <svg className="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
                          </svg>
                        </button>
                        <div>
                          <h3 className="font-semibold text-white text-base">{p.metadata.name}</h3>
                          <span className="text-xs text-slate-400 font-mono">Namespace: {p.metadata.namespace}</span>
                        </div>
                        <div className="border-t border-white/5 pt-2 text-xs space-y-1.5 text-slate-400">
                          <div>
                            <span className="font-medium text-slate-300">Max Duration:</span> {p.spec.safety?.maxDuration || 'No limit'}
                          </div>
                          <div>
                            <span className="font-medium text-slate-300">Max Affected Pods:</span> {p.spec.safety?.maxAffectedPods || 'No limit'}
                          </div>
                          <div>
                            <span className="font-medium text-slate-300">Forbidden Namespaces:</span>{' '}
                            {p.spec.safety?.forbiddenNamespaces?.join(', ') || 'None'}
                          </div>
                          <div>
                            <span className="font-medium text-slate-300">Forbidden Node Pools:</span>{' '}
                            {p.spec.safety?.forbiddenNodePools?.join(', ') || 'None'}
                          </div>
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </div>
            )}

            {/* TAB CONTENT: Events */}
            {activeTab === 'events' && (
              <div className="glass rounded-2xl overflow-hidden border border-white/5">
                <div className="p-5 border-b border-white/5 flex justify-between items-center">
                  <h2 className="text-lg font-bold text-white">Live System Events</h2>
                </div>
                <div className="p-4 space-y-2 max-h-[500px] overflow-y-auto">
                  {events.length === 0 ? (
                    <div className="text-center py-6 text-slate-400 italic">No events found matching mayhem controller</div>
                  ) : (
                    events.map((evt, idx) => (
                      <div key={idx} className="p-3 bg-white/5 rounded-xl border border-white/5 flex items-start gap-3">
                        <div
                          className={`w-2 h-2 rounded-full mt-1.5 flex-shrink-0 ${
                            evt.type === 'Warning' ? 'bg-red-400 animate-pulse' : 'bg-emerald-400'
                          }`}
                        />
                        <div className="flex-1 text-xs space-y-1">
                          <div className="flex justify-between items-center">
                            <span className="font-semibold text-white">{evt.reason}</span>
                            <span className="text-slate-400 font-mono text-[10px]">{evt.lastTimestamp || evt.firstTimestamp}</span>
                          </div>
                          <p className="text-slate-300">{evt.message}</p>
                          <div className="text-[10px] text-slate-400 font-mono">
                            Target: {evt.involvedObject.kind}/{evt.involvedObject.name}
                          </div>
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </div>
            )}
          </div>

          {/* Right Column: Controls Panel */}
          <div className="space-y-6">
            {/* Launch Fault Injection */}
            <div className="glass p-6 rounded-2xl space-y-4 border border-white/5 glow-red">
              <h2 className="text-lg font-bold text-white flex items-center gap-2">
                <svg className="w-5 h-5 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
                </svg>
                Control Console
              </h2>

              <div className="flex border-b border-white/5 pb-2 mb-2 gap-3 text-xs">
                <button
                  type="button"
                  onClick={() => {}}
                  className="font-bold text-red-400 border-b-2 border-red-500 pb-1"
                >
                  Direct Run
                </button>
              </div>

              <form onSubmit={submitExperiment} className="space-y-3">
                <div>
                  <label className="block text-xs text-slate-400 font-medium mb-1">Experiment Name</label>
                  <input
                    type="text"
                    required
                    value={formName}
                    onChange={(e) => setFormName(e.target.value)}
                    placeholder="e.g. latency-spike-test"
                    className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-red-500"
                  />
                </div>

                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs text-slate-400 font-medium mb-1">Namespace</label>
                    <select
                      value={formNamespace}
                      onChange={(e) => handleNamespaceChange(e.target.value)}
                      className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-red-500"
                    >
                      {namespaces.map((ns) => (
                        <option key={ns} value={ns}>
                          {ns}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div>
                    <label className="block text-xs text-slate-400 font-medium mb-1">Target Kind</label>
                    <select
                      value={formKind}
                      onChange={(e) => setFormKind(e.target.value)}
                      className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-red-500"
                    >
                      <option value="Deployment">Deployment</option>
                      <option value="StatefulSet">StatefulSet</option>
                      <option value="DaemonSet">DaemonSet</option>
                      <option value="Pod">Pod</option>
                      <option value="Namespace">Namespace</option>
                    </select>
                  </div>
                </div>

                <div>
                  <label className="block text-xs text-slate-400 font-medium mb-1">Target Name</label>
                  <select
                    value={formTargetName}
                    onChange={(e) => setFormTargetName(e.target.value)}
                    className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-red-500"
                  >
                    {getWorkloadOptions().map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </select>
                </div>

                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs text-slate-400 font-medium mb-1">Action Type</label>
                    <select
                      value={formAction}
                      onChange={(e) => setFormAction(e.target.value)}
                      className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-red-500"
                    >
                      <option value="PodKill">PodKill</option>
                      <option value="CPUStress">CPU Stress</option>
                      <option value="MemoryStress">Memory Stress</option>
                      <option value="NetworkLatency">Network Latency</option>
                      <option value="PacketLoss">Packet Loss</option>
                      <option value="DNSFailure">DNS Failure</option>
                      <option value="DiskStress">Disk Stress</option>
                      <option value="NodeCordon">Node Cordon</option>
                      <option value="NodeDrain">Node Drain</option>
                    </select>
                  </div>
                  <div>
                    <label className="block text-xs text-slate-400 font-medium mb-1">Duration</label>
                    <input
                      type="text"
                      required
                      value={formDuration}
                      onChange={(e) => setFormDuration(e.target.value)}
                      placeholder="e.g. 30s, 5m"
                      className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-sm focus:outline-none focus:border-red-500"
                    />
                  </div>
                </div>

                {/* Parameters configuration */}
                <div className="border-t border-white/5 pt-3 mt-3">
                  <h3 className="text-xs font-semibold text-white mb-2">Parameters (Optional)</h3>
                  <div className="grid grid-cols-2 gap-3 text-xs">
                    <div>
                      <label className="block text-slate-400 mb-1">CPU Load (%)</label>
                      <input
                        type="number"
                        value={formCpuLoad}
                        onChange={(e) => setFormCpuLoad(e.target.value)}
                        placeholder="80"
                        className="w-full px-2.5 py-1.5 bg-[#090a0f] border border-white/10 rounded-lg text-white focus:outline-none focus:border-red-500"
                      />
                    </div>
                    <div>
                      <label className="block text-slate-400 mb-1">Memory Size</label>
                      <input
                        type="text"
                        value={formMemSize}
                        onChange={(e) => setFormMemSize(e.target.value)}
                        placeholder="128Mi"
                        className="w-full px-2.5 py-1.5 bg-[#090a0f] border border-white/10 rounded-lg text-white focus:outline-none focus:border-red-500"
                      />
                    </div>
                    <div>
                      <label className="block text-slate-400 mb-1">Latency</label>
                      <input
                        type="text"
                        value={formLatency}
                        onChange={(e) => setFormLatency(e.target.value)}
                        placeholder="100ms"
                        className="w-full px-2.5 py-1.5 bg-[#090a0f] border border-white/10 rounded-lg text-white focus:outline-none focus:border-red-500"
                      />
                    </div>
                    <div>
                      <label className="block text-slate-400 mb-1">Max Affected Pods</label>
                      <input
                        type="text"
                        value={formMaxPods}
                        onChange={(e) => setFormMaxPods(e.target.value)}
                        placeholder="1"
                        className="w-full px-2.5 py-1.5 bg-[#090a0f] border border-white/10 rounded-lg text-white focus:outline-none focus:border-red-500"
                      />
                    </div>
                  </div>
                </div>

                <div className="flex gap-2.5 pt-3">
                  <button
                    type="submit"
                    className="flex-1 py-2.5 bg-red-500 hover:bg-red-600 text-white rounded-lg font-bold text-sm tracking-wide transition shadow-lg shadow-red-500/20"
                  >
                    INJECT FAULT
                  </button>
                </div>
              </form>

              {/* Schedule launcher form */}
              <div className="border-t border-white/5 pt-4 mt-4">
                <h3 className="text-xs font-semibold text-white mb-2">Schedule This Chaos</h3>
                <form onSubmit={submitSchedule} className="space-y-3">
                  <div className="grid grid-cols-2 gap-3">
                    <div>
                      <label className="block text-xs text-slate-400 font-medium mb-1">Schedule Name</label>
                      <input
                        type="text"
                        required
                        value={schedFormName}
                        onChange={(e) => setSchedFormName(e.target.value)}
                        placeholder="e.g. periodic-kill"
                        className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-xs focus:outline-none focus:border-red-500"
                      />
                    </div>
                    <div>
                      <label className="block text-xs text-slate-400 font-medium mb-1">Cron Expression</label>
                      <input
                        type="text"
                        required
                        value={schedFormCron}
                        onChange={(e) => setSchedFormCron(e.target.value)}
                        placeholder="*/5 * * * *"
                        className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-xs focus:outline-none focus:border-red-500"
                      />
                    </div>
                  </div>
                  <div>
                    <label className="block text-xs text-slate-400 font-medium mb-1">Concurrency Policy</label>
                    <select
                      value={schedFormConcurrency}
                      onChange={(e) => setSchedFormConcurrency(e.target.value)}
                      className="w-full px-3 py-2 bg-[#090a0f] border border-white/10 rounded-lg text-white text-xs focus:outline-none focus:border-red-500"
                    >
                      <option value="Allow">Allow</option>
                      <option value="Forbid">Forbid</option>
                      <option value="Replace">Replace</option>
                    </select>
                  </div>
                  <button
                    type="submit"
                    className="w-full py-2 bg-white/5 hover:bg-white/10 text-white rounded-lg font-bold text-xs transition border border-white/10"
                  >
                    CREATE SCHEDULE
                  </button>
                </form>
              </div>
            </div>
          </div>
        </div>
      </main>

      {/* Footer */}
      <footer className="glass border-t border-white/5 py-6 px-6 text-center text-xs text-slate-400 mt-auto">
        <div className="max-w-7xl mx-auto flex justify-between items-center">
          <span>Mayhem Chaos Engineering Platform &copy; 2026</span>
          <div className="flex gap-4">
            <a href="#" className="hover:text-white transition">Documentation</a>
            <a href="#" className="hover:text-white transition">GitHub</a>
          </div>
        </div>
      </footer>
    </div>
  );
}
