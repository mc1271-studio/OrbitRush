// Orbit Rush 1.2.2 moderation client. Windows Forms / .NET Framework 4.8.
// No administrator privileges on Windows, enrolled operators use per-user DPAPI.
using System;
using System.Collections.Generic;
using System.Drawing;
using System.IO;
using System.Security.Cryptography;
using System.Net;
using System.Net.Http;
using System.Net.Http.Headers;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;
using System.Reflection;
[assembly: AssemblyVersion("1.2.2.0")]
[assembly: AssemblyProduct("Orbit Rush Moderation")]
[assembly: AssemblyCompany("MC1271 STUDIO")]

sealed class Report {
 public long id {get; set;}
 public string target {get; set;}
 public string reporter {get; set;}
 public string name {get; set;}
 public string reason {get; set;}
 public bool banned {get; set;}
 public long created {get; set;}
}
sealed class Batch {public Report[] reports {get; set;}}
sealed class Receipt {public bool ok {get; set;} public string target {get; set;} public bool banned {get; set;}}
sealed class OrbitAdmin : Form {
 const string Origin="https://play.mc1271.dpdns.org/v1/admin/";
 readonly HttpClient api=new HttpClient(new HttpClientHandler{AllowAutoRedirect=false,UseCookies=false}){Timeout=TimeSpan.FromSeconds(15)};
 readonly JavaScriptSerializer json=new JavaScriptSerializer();
 readonly TextBox secret=new TextBox{UseSystemPasswordChar=true,MaxLength=512};
 readonly TextBox detail=new TextBox{Multiline=true,ReadOnly=true,ScrollBars=ScrollBars.Vertical};
 readonly Label status=new Label{AutoEllipsis=true};
 readonly ListView rows=new ListView{View=View.Details,FullRowSelect=true,MultiSelect=false,HideSelection=false};
 readonly Button refresh=new Button{Text="刷新记录"}, older=new Button{Text="上一批举报"}, ban=new Button{Text="封禁账号"}, allow=new Button{Text="解除封禁"};
 long cursor=0;
 bool busy=false;
 [STAThread] static void Main(){
  ServicePointManager.SecurityProtocol=SecurityProtocolType.Tls12;
  Application.EnableVisualStyles();
  Application.SetCompatibleTextRenderingDefault(false);
  Application.Run(new OrbitAdmin());
 }
 void Place(Control c,int x,int y,int w,int h){
  c.SetBounds(x,y,w,h);Controls.Add(c);
  if(c is Button){
   c.ForeColor=Color.White;c.BackColor=Color.FromArgb(24,70,112);
   ((Button)c).FlatStyle=FlatStyle.Flat;((Button)c).FlatAppearance.BorderSize=0;
  }else if(c is TextBox||c is ListView){
   c.ForeColor=Color.White;c.BackColor=Color.FromArgb(18,36,57);
  }else c.ForeColor=Color.FromArgb(184,218,238);
 }
 public OrbitAdmin(){
  Text="Orbit Rush   /   举报管理     1.2.2";Font=new Font("Microsoft YaHei UI",10);
  BackColor=Color.FromArgb(8,20,37);ClientSize=new Size(965,670);
  AutoScaleMode=AutoScaleMode.Dpi;StartPosition=FormStartPosition.CenterScreen;
  FormBorderStyle=FormBorderStyle.FixedSingle;MaximizeBox=false;
  Place(new Label{Text="ORBIT RUSH    /    安全中心",Font=new Font(Font.FontFamily,17,FontStyle.Bold)},24,20,450,40);
  Place(new Label{Text="MC1271 STUDIO     •     play.mc1271.dpdns.org",TextAlign=ContentAlignment.MiddleRight},513,20,425,34);
  Place(new Label{Text="管理密钥"},26,80,90,32);Place(secret,121,77,510,33);
  Place(refresh,650,72,125,36);Place(older,787,72,153,36);
  Place(rows,25,130,915,267);
  foreach(var item in new[]{new KeyValuePair<string,int>("编号",72),new KeyValuePair<string,int>("提交时间",170),new KeyValuePair<string,int>("被举报玩家",191),new KeyValuePair<string,int>("账号状态",99),new KeyValuePair<string,int>("原因",345)})rows.Columns.Add(item.Key,item.Value);
  Place(detail,25,414,915,123);Place(status,25,565,580,76);
  Place(ban,635,565,147,45);Place(allow,793,565,147,45);
  ban.BackColor=Color.FromArgb(151,46,66);allow.BackColor=Color.FromArgb(13,106,108);
  refresh.Click+=async(s,e)=>await LoadPage(0);
  older.Click+=async(s,e)=>{if(rows.Items.Count>0)await LoadPage(((Report)rows.Items[rows.Items.Count-1].Tag).id);};
  ban.Click+=async(s,e)=>await Moderate(true);allow.Click+=async(s,e)=>await Moderate(false);
  rows.SelectedIndexChanged+=(s,e)=>UpdateView();
  secret.TextChanged+=(s,e)=>{rows.Items.Clear();UpdateView();};
  FormClosed+=(s,e)=>{api.Dispose();secret.Clear();};
  status.Text="输入现有管理密钥，或用 Initialize-Admin.cmd 首次设置。手动输入的密钥仅本次有效。";
  LoadEnrollment();
  AcceptButton=refresh;UpdateView();
 }
 // A local record is never created by the player client or by a manual login.
 void LoadEnrollment(){
  byte[] key=null;
  try{
   string path=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
     "MC1271","OrbitRushAdmin","admin.dpapi");
   if(!File.Exists(path))return;
   if(new FileInfo(path).Length>16384)throw new InvalidDataException();
   key=ProtectedData.Unprotect(File.ReadAllBytes(path),
       Encoding.ASCII.GetBytes("MC1271/OrbitRushAdmin/play.mc1271.dpdns.org/v1"),
       DataProtectionScope.CurrentUser);
   if(key.Length!=64)throw new InvalidDataException();
   string text=Encoding.ASCII.GetString(key);
   if(!Regex.IsMatch(text,@"\A[0-9a-f]{64}\z"))throw new InvalidDataException();
   secret.Text=text;
   secret.ClearUndo();
   status.Text="已载入本机加密密钥，点击刷新记录验证权限。手动输入可临时替换。";
  }catch(Exception){
   secret.Clear();secret.ClearUndo();
   status.Text="无法读取本机密钥。请使用设置时的 Windows 用户，或手动输入现有密钥。";
  }finally{if(key!=null)Array.Clear(key,0,key.Length);}
 }
 Report Selected{get{return rows.SelectedItems.Count==1?(Report)rows.SelectedItems[0].Tag:null;}}
 void UpdateView(){
  var r=Selected;secret.Enabled=!busy;refresh.Enabled=!busy;
  older.Enabled=!busy&&rows.Items.Count>=100;
  ban.Enabled=!busy&&r!=null&&!r.banned;allow.Enabled=!busy&&r!=null&&r.banned;
  detail.Text=r==null?"选择一条举报查看完整内容。":
   "账号 ID    "+r.target+"    /    "+r.name+"\r\n举报人 ID    "+r.reporter+"\r\n\r\n"+r.reason;
 }
 async Task<T> Call<T>(string path,object body){
  var k=secret.Text.Trim();
  if(k.Length<32||Regex.IsMatch(k,@"\s"))throw new InvalidOperationException("请输入正确的 ADMIN_KEY。");
  using(var req=new HttpRequestMessage(body==null?HttpMethod.Get:HttpMethod.Post,Origin+path)){
   req.Headers.Authorization=new AuthenticationHeaderValue("Bearer",k);
   if(body!=null)req.Content=new StringContent(json.Serialize(body),Encoding.UTF8,"application/json");
   using(var resp=await api.SendAsync(req)){
    if(!resp.IsSuccessStatusCode)throw new InvalidOperationException("请求失败，HTTP "+(int)resp.StatusCode+"。请检查密钥和服务状态。");
    return json.Deserialize<T>(await resp.Content.ReadAsStringAsync());
   }
  }
 }
 async Task LoadPage(long before){
  busy=true;UpdateView();status.Text="正在读取…";
  try{
   var batch=await Call<Batch>("reports"+(before>0?"?before="+before:""),null);
   if(batch==null||batch.reports==null)throw new InvalidOperationException("返回格式不正确。");
   rows.Items.Clear();cursor=before;
   foreach(var r in batch.reports){
    var date=DateTimeOffset.FromUnixTimeSeconds(r.created).LocalDateTime.ToString("yyyy-MM-dd HH:mm");
    rows.Items.Add(new ListViewItem(new[]{r.id.ToString(),date,r.name,r.banned?"已封禁":"正常",(r.reason??"").Replace("\n"," ")}){Tag=r});
   }
   status.Text="已读取 "+rows.Items.Count+" 条举报。列表使用本地时间。";
  }catch(InvalidOperationException e){status.Text=e.Message;}
  catch(Exception){status.Text="服务暂不可用，请检查网络或部署配置。";}
  finally{busy=false;UpdateView();}
 }
 async Task Moderate(bool blocked){
  var r=Selected;
  if(r==null||r.banned==blocked||busy||!Regex.IsMatch(r.target,"^[0-9a-f]{32}$"))return;
  var action=blocked?"封禁":"解封";
  if(MessageBox.Show(this,action+"玩家 "+r.name+"？\r\nID  "+r.target+"\r\n该操作影响此账号的全部在线功能。","确认处理",MessageBoxButtons.YesNo,MessageBoxIcon.Warning,MessageBoxDefaultButton.Button2)!=DialogResult.Yes)return;
  busy=true;UpdateView();status.Text="正在提交处理结果…";
  try{
   var result=await Call<Receipt>("ban",new{target=r.target,banned=blocked});
   if(!result.ok||result.target!=r.target||result.banned!=blocked)throw new InvalidOperationException();
   await LoadPage(cursor);
   if(rows.Items.Count>0)status.Text="已"+action+"账号 "+r.target+"。";
  }catch(Exception){status.Text="未能确认处理结果，请先刷新核对账号状态。";}
  finally{busy=false;UpdateView();}
 }
}
