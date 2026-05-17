const API_BASE = '/api';

function formatDate(timestamp) {
    const d = new Date(timestamp * 1000);
    return d.toLocaleString('zh-CN', {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit'
    });
}

function formatDateOnly(timestamp) {
    const d = new Date(timestamp * 1000);
    return d.toLocaleDateString('zh-CN', {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit'
    });
}

function getDefaultOpenTime() {
    const d = new Date();
    d.setFullYear(d.getFullYear() + 1);
    d.setHours(0, 0, 0, 0);
    return d.toISOString().slice(0, 16);
}

function getOpenMethodText(method) {
    const methods = {
        date: '📅 日期自动',
        password: '🔑 密码解锁',
        location: '📍 位置解锁'
    };
    return methods[method] || method;
}

function simpleMarkdownParse(text) {
    if (!text) return '';
    let html = text
        .replace(/^### (.*$)/gm, '<h3>$1</h3>')
        .replace(/^## (.*$)/gm, '<h2>$1</h2>')
        .replace(/^# (.*$)/gm, '<h1>$1</h1>')
        .replace(/\*\*(.*)\*\*/g, '<strong>$1</strong>')
        .replace(/\*(.*)\*/g, '<em>$1</em>')
        .replace(/`([^`]+)`/g, '<code>$1</code>')
        .replace(/^> (.*$)/gm, '<blockquote>$1</blockquote>')
        .replace(/^- (.*$)/gm, '<li>$1</li>')
        .replace(/^\d+\. (.*$)/gm, '<li>$1</li>');
    html = html.replace(/(<li>.*<\/li>)/s, (match) => {
        return '<ul>' + match + '</ul>';
    });
    html = html.replace(/\n\n/g, '</p><p>');
    html = '<p>' + html + '</p>';
    html = html.replace(/<p><h/g, '<h');
    html = html.replace(/<\/h\d><\/p>/g, (match) => match.replace('</p>', ''));
    return html;
}

async function loadStats() {
    try {
        const res = await fetch(API_BASE + '/stats?years=5');
        const data = await res.json();
        document.getElementById('totalCapsules').textContent = data.total;
        document.getElementById('thisYearCapsules').textContent = data.thisYear;
        document.getElementById('openedCapsules').textContent = data.opened;
        document.getElementById('futureCapsules').textContent = data.futureCount;
        
        const futureList = document.getElementById('futureList');
        if (data.futurePreview && data.futurePreview.length > 0) {
            futureList.innerHTML = data.futurePreview.map(item => `
                <div class="future-item">
                    <div class="future-item-title">${item.title}</div>
                    <div class="future-item-date">预计开启: ${formatDateOnly(item.openTime)} (${item.year}年)</div>
                </div>
            `).join('');
        } else {
            futureList.innerHTML = '<p class="empty-text">暂无即将开启的胶囊</p>';
        }
    } catch (e) {
        console.error('加载统计失败', e);
    }
}

async function loadRecentCapsules() {
    try {
        const res = await fetch(API_BASE + '/capsules');
        const capsules = await res.json();
        const container = document.getElementById('recentCapsules');
        if (capsules.length === 0) {
            container.innerHTML = '<p class="empty-text">还没有胶囊，去创建第一个吧！</p>';
            return;
        }
        const recent = capsules.slice(0, 5);
        container.innerHTML = recent.map(c => {
            const statusClass = c.isOpen ? 'opened' : 'locked';
            const statusText = c.isOpen ? '已开启' : '未开启';
            return `
                <div class="capsule-card ${statusClass}" onclick="window.location.href='capsule.html?id=${c.id}'">
                    <div class="capsule-title">${c.title}</div>
                    <div class="capsule-meta">
                        <span class="capsule-status ${c.isOpen ? 'status-opened' : 'status-locked'}">${statusText}</span>
                        密封于: ${formatDateOnly(c.sealTime)} | 
                        开启方式: ${getOpenMethodText(c.openMethod)}
                    </div>
                </div>
            `;
        }).join('');
    } catch (e) {
        console.error('加载胶囊列表失败', e);
    }
}

function onOpenMethodChange() {
    const method = document.getElementById('openMethod').value;
    const passwordGroup = document.getElementById('passwordGroup');
    const locationGroup = document.getElementById('locationGroup');
    passwordGroup.classList.add('hidden');
    locationGroup.classList.add('hidden');
    if (method === 'password') {
        passwordGroup.classList.remove('hidden');
    } else if (method === 'location') {
        locationGroup.classList.remove('hidden');
    }
}

async function handleCreateCapsule(e) {
    e.preventDefault();
    const title = document.getElementById('title').value;
    const content = document.getElementById('content').value;
    const imagesText = document.getElementById('images').value;
    const openMethod = document.getElementById('openMethod').value;
    const openTime = new Date(document.getElementById('openTime').value).getTime() / 1000;
    const password = document.getElementById('password').value || '';
    const location = document.getElementById('location').value || '';
    const images = imagesText.split('\n').map(u => u.trim()).filter(u => u);
    try {
        const res = await fetch(API_BASE + '/capsule', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ title, content, images, openTime, openMethod, password, location })
        });
        const data = await res.json();
        if (data.success) {
            alert('✅ 胶囊密封成功！');
            window.location.href = 'timeline.html';
        } else {
            alert('❌ 创建失败: ' + (data.error || '未知错误'));
        }
    } catch (e) {
        alert('❌ 创建失败: ' + e.message);
    }
}

function togglePreview() {
    const previewArea = document.getElementById('previewArea');
    const content = document.getElementById('content').value;
    if (previewArea.classList.contains('hidden')) {
        previewArea.innerHTML = simpleMarkdownParse(content);
        previewArea.classList.remove('hidden');
    } else {
        previewArea.classList.add('hidden');
    }
}

async function loadCapsuleDetail() {
    const params = new URLSearchParams(window.location.search);
    const id = params.get('id');
    if (!id) {
        document.getElementById('capsuleContent').innerHTML = '<p class="empty-text">无效的胶囊ID</p>';
        return;
    }
    try {
        const res = await fetch(API_BASE + '/capsule/' + id);
        const capsule = await res.json();
        renderCapsuleDetail(capsule);
    } catch (e) {
        document.getElementById('capsuleContent').innerHTML = '<p class="empty-text">加载失败</p>';
    }
}

function renderCapsuleDetail(capsule) {
    const container = document.getElementById('capsuleContent');
    const now = Math.floor(Date.now() / 1000);
    const canAutoOpen = capsule.openMethod === 'date' && now >= capsule.openTime;
    if (!capsule.isOpen && !canAutoOpen) {
        if (capsule.openMethod === 'password') {
            container.innerHTML = `
                <div class="unlock-form">
                    <h3>🔐 胶囊已密封</h3>
                    <p style="margin-bottom: 20px; color: #666;">
                        标题: ${capsule.title}<br>
                        密封于: ${formatDate(capsule.sealTime)}<br>
                        可开启时间: ${formatDate(capsule.openTime)}
                    </p>
                    <input type="password" id="unlockPassword" class="form-input" placeholder="输入解锁密码">
                    <button class="btn btn-primary" style="margin-top: 15px;" onclick="unlockCapsule('${capsule.id}')">🔓 解锁</button>
                    <div id="unlockError" class="error-message"></div>
                </div>
            `;
        } else if (capsule.openMethod === 'location') {
            container.innerHTML = `
                <div class="unlock-form">
                    <h3>📍 位置解锁</h3>
                    <p style="margin-bottom: 20px; color: #666;">
                        标题: ${capsule.title}<br>
                        密封于: ${formatDate(capsule.sealTime)}<br>
                        解锁位置: ${capsule.location || '未设置'}<br>
                        可开启时间: ${formatDate(capsule.openTime)}
                    </p>
                    <p style="color: #ffa502; font-size: 0.9rem;">请到达指定位置后解锁</p>
                    <button class="btn btn-primary" style="margin-top: 15px;" onclick="checkLocation('${capsule.id}')">📍 我已到达</button>
                    <div id="unlockError" class="error-message"></div>
                </div>
            `;
        } else {
            container.innerHTML = `
                <div class="unlock-form">
                    <h3>⏳ 胶囊密封中</h3>
                    <p style="color: #666; line-height: 2;">
                        标题: ${capsule.title}<br>
                        密封于: ${formatDate(capsule.sealTime)}<br>
                        自动开启时间: ${formatDate(capsule.openTime)}<br>
                        请耐心等待开启时刻的到来~
                    </p>
                    <div style="margin-top: 20px; padding: 15px; background: #fffbea; border-radius: 10px;">
                        <p>🔒 内容已加密，未到时间无法查看</p>
                    </div>
                </div>
            `;
        }
        return;
    }
    const contentHtml = simpleMarkdownParse(capsule.content || '');
    const imagesHtml = (capsule.images && capsule.images.length > 0) ? `
        <div class="capsule-images">
            ${capsule.images.map(img => `<img src="${img}" alt="胶囊图片" onclick="window.open('${img}')">`).join('')}
        </div>
    ` : '';
    container.innerHTML = `
        <div class="capsule-detail-header">
            <h2 class="capsule-detail-title">${capsule.title}</h2>
            <div class="capsule-detail-meta">
                <span>📅 密封于: ${formatDate(capsule.sealTime)}</span>
                <span>🔓 开启于: ${formatDate(capsule.openTime)}</span>
                <span>🔐 开启方式: ${getOpenMethodText(capsule.openMethod)}</span>
                <span class="capsule-status status-opened">已开启</span>
            </div>
        </div>
        <div class="capsule-detail-content">
            ${contentHtml}
        </div>
        ${imagesHtml}
        <div class="share-section">
            <h3>🔗 分享此胶囊</h3>
            <p style="color: #666; margin-bottom: 10px;">生成只读分享链接，与朋友分享这份记忆</p>
            <button class="btn btn-accent" onclick="createShare('${capsule.id}')">生成分享链接</button>
            <div id="shareLinkContainer" class="hidden" style="margin-top: 15px;">
                <div class="share-link">
                    <input type="text" id="shareLink" readonly>
                    <button class="btn btn-secondary" onclick="copyShareLink()">复制</button>
                </div>
            </div>
        </div>
    `;
}

async function unlockCapsule(id) {
    const password = document.getElementById('unlockPassword').value;
    const errorDiv = document.getElementById('unlockError');
    try {
        const res = await fetch(API_BASE + '/unlock/' + id, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ password })
        });
        const data = await res.json();
        if (data.success) {
            location.reload();
        } else {
            errorDiv.textContent = data.error || '解锁失败';
        }
    } catch (e) {
        errorDiv.textContent = '解锁失败: ' + e.message;
    }
}

function checkLocation(id) {
    document.getElementById('unlockError').textContent = '📍 位置解锁功能需要集成地图API，当前为演示模式，直接解锁...';
    setTimeout(() => {
        if (confirm('是否确认已到达指定位置？')) {
            unlockCapsule(id);
        }
    }, 1000);
}

async function createShare(id) {
    try {
        const res = await fetch(API_BASE + '/share/' + id, { method: 'POST' });
        const data = await res.json();
        if (data.success) {
            const fullUrl = window.location.origin + data.url;
            document.getElementById('shareLink').value = fullUrl;
            document.getElementById('shareLinkContainer').classList.remove('hidden');
        }
    } catch (e) {
        alert('生成分享链接失败');
    }
}

function copyShareLink() {
    const input = document.getElementById('shareLink');
    input.select();
    document.execCommand('copy');
    alert('✅ 链接已复制到剪贴板');
}

let allCapsules = [];
let currentFilter = 'all';

async function loadTimeline() {
    try {
        const res = await fetch(API_BASE + '/capsules');
        allCapsules = await res.json();
        renderTimeline();
    } catch (e) {
        document.getElementById('timeline').innerHTML = '<p class="empty-text">加载失败</p>';
    }
}

function filterTimeline(filter) {
    currentFilter = filter;
    document.querySelectorAll('.timeline-filters .btn').forEach(btn => btn.classList.remove('active'));
    event.target.classList.add('active');
    renderTimeline();
}

function renderTimeline() {
    const container = document.getElementById('timeline');
    let capsules = allCapsules;
    if (currentFilter === 'opened') {
        capsules = allCapsules.filter(c => c.isOpen);
    } else if (currentFilter === 'sealed') {
        capsules = allCapsules.filter(c => !c.isOpen);
    }
    if (capsules.length === 0) {
        container.innerHTML = '<p class="empty-text">暂无胶囊</p>';
        return;
    }
    container.innerHTML = capsules.map(c => {
        const statusClass = c.isOpen ? 'opened' : 'locked';
        const preview = c.isOpen ? '点击查看内容' : '内容已密封';
        return `
            <div class="timeline-item ${statusClass}" onclick="window.location.href='capsule.html?id=${c.id}'">
                <div class="timeline-date">${formatDate(c.createdAt)}</div>
                <div class="timeline-title">${c.title}</div>
                <div class="timeline-preview">
                    ${c.isOpen ? '✅ 已开启' : '🔒 ' + getOpenMethodText(c.openMethod) + ' | 开启时间: ' + formatDateOnly(c.openTime)}
                </div>
            </div>
        `;
    }).join('');
}

async function loadSharedCapsule() {
    const params = new URLSearchParams(window.location.search);
    const token = params.get('token');
    if (!token) {
        document.getElementById('sharedContent').innerHTML = '<p class="empty-text">无效的分享链接</p>';
        return;
    }
    try {
        const res = await fetch(API_BASE + '/shared?token=' + token);
        const data = await res.json();
        if (data.error) {
            document.getElementById('sharedContent').innerHTML = '<p class="empty-text">分享链接无效或已过期</p>';
            return;
        }
        const contentHtml = simpleMarkdownParse(data.content || '');
        const imagesHtml = (data.images && data.images.length > 0) ? `
            <div class="capsule-images">
                ${data.images.map(img => `<img src="${img}" alt="胶囊图片" onclick="window.open('${img}')">`).join('')}
            </div>
        ` : '';
        document.getElementById('sharedContent').innerHTML = `
            <div class="capsule-detail-header">
                <h2 class="capsule-detail-title">${data.title}</h2>
                <div style="margin-top: 10px; padding: 10px; background: #f0f8ff; border-radius: 8px; color: #667eea; font-size: 0.9rem;">
                    🔗 这是一个分享的胶囊，来自朋友的记忆分享
                </div>
            </div>
            <div class="capsule-detail-content">
                ${contentHtml}
            </div>
            ${imagesHtml}
        `;
    } catch (e) {
        document.getElementById('sharedContent').innerHTML = '<p class="empty-text">加载失败</p>';
    }
}

function switchTab(tab) {
    document.querySelectorAll('.tab-btn').forEach(btn => btn.classList.remove('active'));
    document.querySelectorAll('.tab-content').forEach(c => c.classList.add('hidden'));
    event.target.classList.add('active');
    document.getElementById(tab + 'Tab').classList.remove('hidden');
    if (tab === 'list') {
        loadSummaries();
    }
}

async function handleCreateSummary(e) {
    e.preventDefault();
    const year = parseInt(document.getElementById('year').value);
    const harvest = document.getElementById('harvest').value;
    const challenge = document.getElementById('challenge').value;
    const regret = document.getElementById('regret').value;
    const goal = document.getElementById('goal').value;
    try {
        const res = await fetch(API_BASE + '/summary', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ year, harvest, challenge, regret, goal })
        });
        const data = await res.json();
        if (data.success) {
            alert('✅ 年度总结保存成功！');
            generateSummaryDoc();
        } else {
            alert('❌ 保存失败');
        }
    } catch (e) {
        alert('❌ 保存失败: ' + e.message);
    }
}

async function loadSummaries() {
    const container = document.getElementById('summaryList');
    try {
        const res = await fetch(API_BASE + '/summaries');
        const summaries = await res.json();
        if (summaries.length === 0) {
            container.innerHTML = '<p class="empty-text">还没有年度总结</p>';
            return;
        }
        container.innerHTML = summaries.map(s => `
            <div class="summary-card">
                <div class="summary-year">📅 ${s.year} 年度总结</div>
                <div class="summary-section">
                    <h4>🌟 最大收获</h4>
                    <p>${s.harvest}</p>
                </div>
                <div class="summary-section">
                    <h4>⚔️ 最大挑战</h4>
                    <p>${s.challenge}</p>
                </div>
                <div class="summary-section">
                    <h4>💔 最大遗憾</h4>
                    <p>${s.regret}</p>
                </div>
                <div class="summary-section">
                    <h4>🎯 明年目标</h4>
                    <p>${s.goal}</p>
                </div>
                <div style="margin-top: 10px; text-align: right; color: #999; font-size: 0.85rem;">
                    创建于: ${formatDate(s.createdAt)}
                </div>
            </div>
        `).join('');
    } catch (e) {
        container.innerHTML = '<p class="empty-text">加载失败</p>';
    }
}

function generateSummaryDoc() {
    const year = document.getElementById('year').value;
    const harvest = document.getElementById('harvest').value;
    const challenge = document.getElementById('challenge').value;
    const regret = document.getElementById('regret').value;
    const goal = document.getElementById('goal').value;
    const docHtml = `
        <div class="generated-doc">
            <h3>📄 格式化年度总结文档</h3>
            <div class="generated-doc-content">
                <h1>${year} 年度总结</h1>
                <p style="color: #999; font-size: 0.9rem; margin-bottom: 20px;">
                    生成时间: ${new Date().toLocaleString('zh-CN')}
                </p>
                
                <h2>🌟 本年最大收获</h2>
                <p>${harvest || '（未填写）'}</p>
                
                <h2>⚔️ 最大挑战</h2>
                <p>${challenge || '（未填写）'}</p>
                
                <h2>💔 最大遗憾</h2>
                <p>${regret || '（未填写）'}</p>
                
                <h2>🎯 明年目标</h2>
                <p>${goal || '（未填写）'}</p>
                
                <hr style="margin: 20px 0; border: none; border-top: 2px dashed #e8e8e8;">
                
                <p style="text-align: center; color: #667eea; font-style: italic;">
                    "每一年都是新的开始，愿你不忘初心，砥砺前行"
                </p>
            </div>
        </div>
    `;
    const container = document.getElementById('generatedDoc');
    container.innerHTML = docHtml;
    container.classList.remove('hidden');
}
